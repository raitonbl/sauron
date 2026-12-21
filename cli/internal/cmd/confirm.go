package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

var errNotConfirmed = errors.New("not confirmed: nothing was changed")

// -y: act without asking.
func bindYes(c *cobra.Command, yes *bool) {
	c.Flags().BoolVarP(yes, "yes", "y", false, "do it without asking")
}

// Refuses, before anything runs, a command that would ask with an input that is not a terminal, such as a
// script's, which never answers: a usage error unless -y is given.
func canAsk(c *cobra.Command, yes bool) error {
	if yes || interactive(c.InOrStdin()) {
		return nil
	}
	return fmt.Errorf("%s asks before it acts, and the input is not a terminal: give -y to act without asking", c.CommandPath())
}

// Says what will happen, then asks for name to be typed; with -y it asks nothing.
func confirm(c *cobra.Command, yes bool, warning, kind, name string) error {
	if yes {
		return nil
	}
	in := c.InOrStdin()
	if _, err := fmt.Fprintf(c.ErrOrStderr(), "%s\nType the %s name to confirm: ", warning, kind); err != nil {
		return asErrored(fmt.Errorf("print: %w", err))
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return asErrored(fmt.Errorf("read the answer: %w", err))
	}
	if strings.TrimSpace(line) != name {
		return asFailure(errNotConfirmed)
	}
	return nil
}

// A terminal, or a reader the caller set, as a test does. A file or a pipe is not one, and neither is the null
// device, a character device too, which a program started with no input reads.
func interactive(in io.Reader) bool {
	f, ok := in.(*os.File)
	if !ok {
		return true
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
}

// Prints one line of what a command did, as kind/name and the word for it: "project/cli added".
func printDone(r *reader, kind, name, done string) error {
	if _, err := fmt.Fprintf(r.out, "%s/%s %s\n", kind, name, done); err != nil {
		return asErrored(fmt.Errorf("print: %w", err))
	}
	return nil
}
