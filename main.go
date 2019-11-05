package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclwrite"
	flag "github.com/spf13/pflag"
)

var GitCommit string
var Version = "v0.0.0"
var Prerelease = "dev"

func main() {
	flag.Usage = usage

	versionP := flag.BoolP("version", "v", false, "show version information")
	outP := flag.StringP("out", "o", "-", "output to a given file, instead of stdout")
	flag.Parse()

	if *versionP {
		versionStr := Version
		if Prerelease != "" {
			versionStr = versionStr + "-" + Prerelease
		}
		fmt.Printf("merge-tfvars %s\n", versionStr)
		os.Exit(0)
	}

	varFilePaths := flag.Args()
	if len(varFilePaths) < 1 {
		flag.Usage()
		os.Exit(1)
	}

	// Pass 1: parse all files and determine which file wins for each attribute.
	// Last file wins, consistent with Terraform's behavior for multiple -var-file arguments.
	var hasErrors bool
	type parsedFile struct {
		hcl  *hclwrite.File
		path string
	}
	var files []parsedFile
	winners := make(map[string]int) // attr name -> index of winning file

	for _, varFilePath := range varFilePaths {
		if strings.HasSuffix(varFilePath, ".json") {
			fmt.Fprintf(os.Stderr, "Error: JSON tfvars not supported; Can't read %s: only native syntax .tfvars files are supported.\n", varFilePath)
			hasErrors = true
			continue
		}

		varFileSrc, err := os.ReadFile(varFilePath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: Failed to read input file; Can't read %s: %s.\n", varFilePath, err)
			hasErrors = true
			continue
		}

		varFile, diags := hclwrite.ParseConfig(varFileSrc, varFilePath, hcl.Pos{Line: 1, Column: 1})
		if diags.HasErrors() {
			for _, diag := range diags {
				fmt.Fprintf(os.Stderr, "Error: %s; %s\n", diag.Summary, diag.Detail)
			}
			hasErrors = true
			continue
		}

		files = append(files, parsedFile{hcl: varFile, path: varFilePath})
		for name := range varFile.Body().Attributes() {
			winners[name] = len(files) - 1
		}
	}

	if hasErrors {
		os.Exit(1)
	}

	// Pass 2: in each file, remove attributes that are overridden by a later file.
	for i, f := range files {
		for name := range f.hcl.Body().Attributes() {
			if winners[name] != i {
				f.hcl.Body().RemoveAttribute(name)
			}
		}
	}

	// Write all files in order, preserving each file's structure and comments.
	var outWr *os.File
	switch *outP {
	case "-":
		outWr = os.Stdout
	default:
		var err error
		outWr, err = os.Create(*outP)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: Failed to open output file; Can't create %s: %s.\n", *outP, err)
			os.Exit(1)
		}
	}

	for _, f := range files {
		_, err := f.hcl.WriteTo(outWr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: Failed to write to output file; Error writing to %s: %s.\n", *outP, err)
			os.Exit(1)
		}
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, "Usage: merge-tfvars [tfvars-files...]\n\nReads the given tfvars files and produces merged output in tfvars format.\nWhen multiple files define the same variable, the last file wins.\n\n")
	flag.PrintDefaults()
}