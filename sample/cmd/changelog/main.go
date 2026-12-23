package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

func render(r io.Reader, w io.Writer) error {
	s := bufio.NewScanner(r)
	for s.Scan() {
		if line := strings.TrimSpace(s.Text()); line != "" {
			if _, err := fmt.Fprintln(w, "- [ ] "+line); err != nil {
				return err
			}
		}
	}
	return s.Err()
}
func main() {
	if err := render(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
