package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// savedCommand is an answer of a model that the user agreed to.
type savedCommand struct {
	Address string `json:"address"`
	Wish    string `json:"wish"`
	answer
}

// savedFile is the content of the file with all saved commands.
type savedFile struct {
	Commands map[string]savedCommand `json:"commands"`
}

func savedPath() (string, error) {
	folder, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("there is no folder for saved commands: %w", err)
	}
	return filepath.Join(folder, "soup", "saved.json"), nil
}

// loadSaved reads the saved commands. It is no error if there is no file yet.
func loadSaved() (map[string]savedCommand, error) {
	path, err := savedPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return make(map[string]savedCommand), nil
	}
	if err != nil {
		return nil, err // has the path
	}
	// Whatever is not understood here would be lost when the file is replaced.
	broken := func(why string) error { return fmt.Errorf("the file %s is broken: %s", path, why) }
	var file savedFile
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&file); err != nil {
		return nil, broken(err.Error())
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, broken("there is something behind the end")
	}
	if file.Commands == nil {
		return nil, broken("it has no commands")
	}
	for name := range file.Commands {
		if !isName(name) {
			return nil, broken(fmt.Sprintf("%q is not a possible name", cut(name, 80)))
		}
	}
	return file.Commands, nil
}

// save adds a command or replaces the one with the same name. The new file takes
// the place of the old one in one go, so that there is never half a file.
func save(name string, s savedCommand) (err error) {
	commands, err := loadSaved() // again, because the user may have taken long to answer
	if err != nil {
		return err
	}
	path, err := savedPath()
	if err != nil {
		return err
	}
	s.Wish = hideLogins(s.Wish) // nothing else can contain a login
	commands[name] = s
	var data bytes.Buffer
	if err := printJSON(&data, savedFile{commands}); err != nil {
		return err
	}

	folder := filepath.Dir(path)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(folder, "saved-*.tmp") // only the owner can read it
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	_, err = f.Write(data.Bytes())
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

const nameRule = "A name has 1 to 64 letters, digits, - and _, and starts with a letter or digit."

// isName reports whether a name follows nameRule. The accents and vowel signs that
// many languages write as characters of their own are parts of letters.
func isName(name string) bool {
	if n := utf8.RuneCountInString(name); n < 1 || n > 64 || !utf8.ValidString(name) || hideLogins(name) != name {
		return false
	}
	for i, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && (i == 0 || r != '-' && r != '_' && !unicode.IsMark(r)) {
			return false
		}
	}
	return true
}

// offerToSave asks for a name for the command that the user agreed to.
func (c *conversation) offerToSave(a *answer) error {
	for {
		name, ok := c.question("Save it under a name? (Enter for no) ")
		if !ok || name == "" {
			return nil
		}
		if !isName(name) {
			fmt.Fprintln(c.out, nameRule)
			continue
		}
		commands, err := loadSaved()
		if err != nil {
			return err
		}
		if _, taken := commands[name]; taken {
			yes, ok := c.confirm(replaceQuestion(name))
			if !ok {
				return nil
			}
			if !yes {
				continue
			}
		}
		return c.save(name, a)
	}
}

func replaceQuestion(name string) string { return "Replace the saved " + name + "? [y/n] " }

func (c *conversation) save(name string, a *answer) error {
	if err := save(name, savedCommand{c.address, c.wish, *a}); err != nil {
		return err
	}
	// A name never needs quotes.
	fmt.Fprintf(c.out, "Saved. This repeats it without a model: soup run %s\n", name)
	return nil
}

// runSaved repeats a saved command. It returns the exit code.
func runSaved(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if wantsHelp(args) {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		fmt.Fprint(stderr, "soup: run needs exactly the name of a saved command, without options: soup run NAME\nsoup --help shows how to use it.\n")
		return 2
	}
	ok, err := repeat(args[0], stdin, stdout, stderr)
	return exitCode(ok, err, stderr)
}

// repeat prints what a saved command finds. If that is nothing, the user can ask a
// model again; then it reports whether they agreed to a new command.
func repeat(name string, stdin io.Reader, stdout, stderr io.Writer) (bool, error) {
	commands, err := loadSaved()
	if err != nil {
		return false, err
	}
	s, ok := commands[name]
	if !ok {
		if len(commands) == 0 {
			return false, fmt.Errorf("there is no saved command %q, and no other either; soup ask can save one", cut(name, 80))
		}
		names := slices.Sorted(maps.Keys(commands))
		return false, fmt.Errorf("there is no saved command %q, only: %s", cut(name, 80), strings.Join(names, ", "))
	}

	// Somebody could have changed the file.
	u, err := parseAsk([]string{s.Address, s.Wish})
	if err == nil && s.Selector == "" {
		err = errors.New("it has no selector")
	}
	if err == nil {
		err = s.check()
	}
	var found *command
	if err == nil {
		found, err = parseArgs(s.command(s.Address))
	}
	if err != nil {
		path, _ := savedPath()
		return false, fmt.Errorf("%s in the file %s cannot be used: %w", name, path, err)
	}

	doc, err := downloadPublic(s.Address, u)
	if err != nil {
		return false, err
	}
	if matches := s.matches(found, doc); len(matches) > 0 {
		return true, found.print(stdout, matches)
	}

	c := &conversation{address: s.Address, wish: s.Wish, in: bufio.NewReader(stdin), out: stderr}
	fmt.Fprintf(stderr, "%s finds nothing any more on %s\n", name, safe(s.Address))
	if yes, _ := c.confirm("Ask again? [y/n] "); !yes {
		return false, nil
	}
	m, err := findModel()
	if err != nil {
		return false, err
	}
	var old strings.Builder
	if err := printJSON(&old, s.answer); err != nil {
		return false, err
	}
	c.tries = []try{{answer: old.String(), problem: "It was right in the past, but the page has changed and it finds nothing any more."}}
	a, err := c.run(m, u, doc)
	if a == nil || err != nil {
		return false, err
	}
	if yes, _ := c.confirm(replaceQuestion(name)); yes {
		return true, c.save(name, a)
	}
	return true, nil
}
