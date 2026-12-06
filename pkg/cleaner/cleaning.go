// Package cleaner contains all the business logic of cleaning (obfuscation + omission) files on different types of content (k8s resources, text files, paths).
package cleaner

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/openshift/must-gather-clean/pkg/fsutil"
	"github.com/openshift/must-gather-clean/pkg/kube"
	"github.com/openshift/must-gather-clean/pkg/obfuscator"
	"github.com/openshift/must-gather-clean/pkg/omitter"
	"github.com/openshift/must-gather-clean/pkg/progress"
	"k8s.io/klog/v2"
)

// Processor is responsible for processing a single input file.
type Processor interface {
	// Process is the end2end method for cleaning (omit + obfuscate path and content of) a file on disk.
	// Will return nil if the file was processed without an error (e.g. through omission) or the error otherwise.
	Process(inputFile string) error
}

// ReadWriteObfuscator is responsible for obfuscating input from an io.Reader and outputting to an io.Writer
type ReadWriteObfuscator interface {
	// ObfuscateReader obfuscates on an agnostic line-based reader and writes to an agnostic writer facility
	ObfuscateReader(inputReader io.Reader, outputWriter io.Writer) error
}

// FileObfuscator is responsible for obfuscating a file on the filesystem and output the result into another file.
type FileObfuscator interface {
	// ObfuscateFile obfuscates a text file and writes the result into the outputFile.
	ObfuscateFile(inputFile string, outputFile string) error
}

// ContentObfuscator wraps any obfuscator and implements ReadWriteObfuscator
type ContentObfuscator struct {
	Obfuscator obfuscator.Obfuscator
}

// FileContentObfuscator obfuscates a file by implementing FileObfuscator and ReadWriteObfuscator.
type FileContentObfuscator struct {
	ContentObfuscator

	inputFolder  string
	outputFolder string
	// progress counts what has been processed, nil when nobody wants to know.
	progress *progress.Tracker
	// defining a lock to avoid collisions while creating the files in a multi-threaded environment
	pathCollisionMutex sync.Mutex
}

// FileProcessor cleans (either omit or obfuscates) a path by implementing Processor.
type FileProcessor struct {
	FileContentObfuscator

	omitter omitter.Omitter
	// omittedKinds are the only kinds of kubernetes resources the omitter can omit, nil when they are not known.
	omittedKinds []string
}

func (c *FileProcessor) Process(path string) error {
	defer c.progress.AddFile()

	omit, err := c.omitter.OmitPath(path)
	if err != nil {
		return err
	}

	if omit {
		c.countOmitted(path)
		return nil
	}

	// parsing every yaml and json file is expensive, so it is only done for the files the omitter may omit
	isKubernetesResource := c.omittedKinds == nil || len(c.omittedKinds) > 0
	var kubeResource *kube.ResourceListWithPath
	if isKubernetesResource {
		kubeResource, err = kube.ReadKubernetesResourceOfKindsFromPath(filepath.Join(c.inputFolder, path), c.omittedKinds)
		if err != nil {
			if errors.Is(err, kube.NoKubernetesResourceError) {
				isKubernetesResource = false
			} else {
				return err
			}
		}
	}

	if isKubernetesResource {
		omit, err := c.omitter.OmitKubeResource(kubeResource)
		if err != nil {
			return err
		}

		if omit {
			c.countOmitted(path)
			return nil
		}
	}

	// obfuscate the text file with updated path name, which can also contain confidential information
	return c.ObfuscateFile(path, c.FileContentObfuscator.Obfuscator.Path(path))
}

// countOmitted counts the bytes of an omitted file as processed: there is nothing more to do with them.
func (c *FileProcessor) countOmitted(path string) {
	if c.progress == nil {
		return
	}
	if stat, err := os.Lstat(filepath.Join(c.inputFolder, path)); err == nil && stat.Mode().IsRegular() {
		c.progress.AddBytes(stat.Size())
	}
}

// countingReadCloser counts the bytes read from the input as processed.
type countingReadCloser struct {
	io.ReadCloser
	progress *progress.Tracker
	read     int64
}

func (c *countingReadCloser) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	c.read += int64(n)
	c.progress.AddBytes(int64(n))
	return n, err
}

func (c *FileContentObfuscator) ObfuscateFile(inputFile string, outputFile string) error {
	reportOnly := len(c.outputFolder) == 0

	readPath := filepath.Join(c.inputFolder, inputFile)
	readPathParentDir := filepath.Dir(readPath)
	writePath := filepath.Join(c.outputFolder, outputFile)
	writePathParentDir := filepath.Dir(writePath)

	if !reportOnly {
		err := fsutil.MkdirAllWithChown(writePathParentDir, readPathParentDir)
		if err != nil {
			return err
		}
	}

	readPathStat, err := os.Lstat(readPath)
	if err != nil {
		return fmt.Errorf("failed to lstat input file %s: %w", readPath, err)
	}

	// symbolic links need some special handling to relink instead of obfuscation
	if fsutil.IsSymbolicLink(readPathStat) {
		if reportOnly {
			return nil
		}
		return c.relinkNonConflictingFileUnderLock(readPath, writePath, readPathStat)
	}

	var inputOsFile io.ReadCloser
	var outputOsFile io.WriteCloser

	inputOsFile, err = os.Open(readPath)
	if err != nil {
		return fmt.Errorf("failed to open '%s': %w", readPath, err)
	}
	var countedInput *countingReadCloser
	if c.progress != nil {
		countedInput = &countingReadCloser{ReadCloser: inputOsFile, progress: c.progress}
		inputOsFile = countedInput
	}
	// the files themselves, which the gzip reader and writer below do not close
	var underlyingInput io.Closer
	var underlyingOutput io.Closer

	if reportOnly {
		outputOsFile = nopCloser{io.Discard}
	} else {
		outputOsFile, err = c.createNonConflictingFileUnderLock(writePath, readPathStat)
		if err != nil {
			return fmt.Errorf("failed to create and open '%s': %w", writePath, err)
		}
	}

	// must-gathers can include gzipped files, handling decompression/recompression here
	if strings.HasSuffix(readPath, ".gz") || strings.HasSuffix(readPath, ".tgz") {
		underlyingInput = inputOsFile
		inputOsFile, err = gzip.NewReader(inputOsFile)
		if err != nil {
			return fmt.Errorf("failed to create a gzip reader when opening '%s': %w", readPath, err)
		}

		if !reportOnly {
			underlyingOutput = outputOsFile
			outputOsFile = gzip.NewWriter(outputOsFile)
		}
	}

	// tar archives need entry-level processing instead of treating the whole binary stream as text
	if strings.HasSuffix(readPath, ".tar.gz") || strings.HasSuffix(readPath, ".tgz") {
		err = c.obfuscateTar(inputOsFile, outputOsFile)
	} else {
		err = c.ObfuscateReader(inputOsFile, outputOsFile)
	}
	if err != nil {
		return fmt.Errorf("failed to obfuscate input file '%s': %w", readPath, err)
	}

	err = inputOsFile.Close()
	if err != nil {
		return fmt.Errorf("failed to close input file '%s': %w", readPath, err)
	}

	err = outputOsFile.Close()
	if err != nil {
		return fmt.Errorf("failed to close output file '%s': %w", writePath, err)
	}

	if underlyingInput != nil {
		if err := underlyingInput.Close(); err != nil {
			return fmt.Errorf("failed to close input file '%s': %w", readPath, err)
		}
	}
	if underlyingOutput != nil {
		if err := underlyingOutput.Close(); err != nil {
			return fmt.Errorf("failed to close output file '%s': %w", writePath, err)
		}
	}

	// should anything not have been read, it is done with as well: a finished file counts for all its bytes
	if countedInput != nil {
		c.progress.AddBytes(readPathStat.Size() - countedInput.read)
	}

	return nil
}

// ioBufferSize is the size of the buffers used to read the input and write the output of a file.
const ioBufferSize = 64 * 1024

type nopCloser struct {
	io.Writer
}

func (nopCloser) Close() error {
	return nil
}

// createNonConflictingFileUnderLock takes the inputFilePath as an argument, validates the existence of the inputFilePath
// If the file exists, this method creates a new file path with the ascending number pattern getting appended to the inputFilePath
// This method returns the newly created file
// Ex: If the inputFilePath is "/tmp/aml" and if the file exists, this method generates "/tmp/xyz.yaml.1".
func (c *FileContentObfuscator) createNonConflictingFileUnderLock(outputFilePath string, inputFileInfo os.FileInfo) (*os.File, error) {
	c.pathCollisionMutex.Lock()
	defer c.pathCollisionMutex.Unlock()

	return fsutil.CreateNonConflictingFile(outputFilePath, inputFileInfo)
}

func (c *FileContentObfuscator) relinkNonConflictingFileUnderLock(readPath string, outputFilePath string, inputFileInfo os.FileInfo) error {
	c.pathCollisionMutex.Lock()
	defer c.pathCollisionMutex.Unlock()

	for fileExt := 0; ; fileExt++ {
		candidatePath := outputFilePath
		if fileExt > 0 {
			candidatePath = fmt.Sprintf("%s.%d", outputFilePath, fileExt)
		}

		err := fsutil.Relink(readPath, candidatePath, inputFileInfo)
		if err == nil {
			return nil
		}
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return err
	}
}

func (c *ContentObfuscator) obfuscateTar(input io.Reader, output io.Writer) (err error) {
	tarReader := tar.NewReader(input)
	tarWriter := tar.NewWriter(output)
	defer func() { err = errors.Join(err, tarWriter.Close()) }()

	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to read tar entry '%w'", err)
		}

		if header.Typeflag != tar.TypeReg {
			if err := tarWriter.WriteHeader(header); err != nil {
				return err
			}
			continue
		}

		var obfuscated bytes.Buffer
		if err := c.ObfuscateReader(tarReader, &obfuscated); err != nil {
			return fmt.Errorf("failed to obfuscate tar entry '%s': %w", header.Name, err)
		}

		header.Size = int64(obfuscated.Len())
		if err := tarWriter.WriteHeader(header); err != nil {
			return err
		}
		if _, err := io.Copy(tarWriter, &obfuscated); err != nil {
			return err
		}
	}

	return nil
}

func (c *ContentObfuscator) ObfuscateReader(inputReader io.Reader, outputWriter io.Writer) error {
	// we don't use bufio.Scanner anymore, since that can not read larger than 4096 byte lines (found in prometheus rules.json)
	reader := bufio.NewReaderSize(inputReader, ioBufferSize)
	writer := bufio.NewWriterSize(outputWriter, ioBufferSize)

	// some obfuscators need to see the lines of a file in order to find what spans several of them
	obfuscateLine := c.Obfuscator.Contents
	if stream, ok := c.Obfuscator.(obfuscator.StreamObfuscator); ok {
		obfuscateLine = stream.NewContentStream()
	}

	for {
		isEOF := false
		line, err := reader.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				if line == "" {
					break
				} else {
					isEOF = true
				}
			} else {
				return err
			}
		}

		// Replace invalid UTF-8 sequences with the RuneError replacement character (U+FFFD)
		// This allows processing files with non-UTF-8 content as seen in kube-controller-manager logs
		if !utf8.ValidString(line) {
			// the line is deliberately not printed: it has not been obfuscated yet
			klog.V(1).Infof("Invalid UTF-8 sequence found in a line of %d bytes, replacing with %s", len(line), string(utf8.RuneError))
			line = strings.ToValidUTF8(line, string(utf8.RuneError))
		}

		contents := obfuscateLine(line)
		_, err = writer.WriteString(contents)
		if err != nil {
			return err
		}

		if isEOF {
			break
		}
	}

	return writer.Flush()
}

func NewFileCleaner(inputPath string, outputPath string, obfuscator obfuscator.Obfuscator, o omitter.Omitter) Processor {
	return NewFileCleanerWithProgress(inputPath, outputPath, obfuscator, o, nil)
}

// NewFileCleanerWithProgress returns a cleaner which counts what it processes in the given tracker, which can be nil.
func NewFileCleanerWithProgress(inputPath string, outputPath string, obfuscator obfuscator.Obfuscator, o omitter.Omitter, tracker *progress.Tracker) Processor {
	var omittedKinds []string
	if lister, ok := o.(omitter.KubeResourceKindLister); ok {
		if kinds, known := lister.OmittedKubeResourceKinds(); known {
			// not nil, even when empty
			omittedKinds = append([]string{}, kinds...)
		}
	}
	return &FileProcessor{
		omittedKinds: omittedKinds,
		FileContentObfuscator: FileContentObfuscator{
			ContentObfuscator: ContentObfuscator{Obfuscator: obfuscator},
			inputFolder:       inputPath,
			outputFolder:      outputPath,
			progress:          tracker,
		},
		omitter: o,
	}
}
