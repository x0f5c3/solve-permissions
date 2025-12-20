package main

import (
    "io/ioutil"
    "os"
    "path/filepath"
    "strings"
    "testing"
)

// helper to write a small script to PATH that prints the given output
func writeScript(t *testing.T, dir, name, content string) string {
    t.Helper()
    path := filepath.Join(dir, name)
    if err := ioutil.WriteFile(path, []byte(content), 0755); err != nil {
        t.Fatalf("writeScript: %v", err)
    }
    if err := os.Chmod(path, 0755); err != nil {
        t.Fatalf("chmod: %v", err)
    }
    return path
}

func TestRun_SOLVE_FROM_NUSHELL_writes_marker_and_calls_usermod(t *testing.T) {
    tmp := t.TempDir()

    // fake stat: print 'dialout'
    writeScript(t, tmp, "stat", "#!/bin/sh\necho dialout\n")

    // fake id: print groups not containing dialout
    writeScript(t, tmp, "id", "#!/bin/sh\necho users\n")

    // fake sudo: record args to a file
    sudoRecord := filepath.Join(tmp, "sudo_args.txt")
    sudoScript := "#!/bin/sh\nprintf '%s ' \"$@\" > \"" + sudoRecord + "\"\nexit 0\n"
    writeScript(t, tmp, "sudo", sudoScript)

    // set PATH so our fakes are found first
    oldPath := os.Getenv("PATH")
    defer os.Setenv("PATH", oldPath)
    os.Setenv("PATH", tmp+string(os.PathListSeparator)+oldPath)

    // create fake device
    dev := filepath.Join(tmp, "ttyACM0")
    if err := ioutil.WriteFile(dev, []byte("device"), 0644); err != nil {
        t.Fatalf("make dev: %v", err)
    }

    // set env for run
    os.Setenv("SOLVE_FROM_NUSHELL", "1")
    os.Setenv("SOLVE_DEVICE", dev)
    os.Setenv("XDG_RUNTIME_DIR", tmp)
    os.Setenv("SUDO_USER", "tester")

    if err := run(); err != nil {
        t.Fatalf("run failed: %v", err)
    }

    // Check sudo was invoked with usermod args
    data, err := ioutil.ReadFile(sudoRecord)
    if err != nil {
        t.Fatalf("read sudo record: %v", err)
    }
    if !strings.Contains(string(data), "usermod -a -G dialout tester") {
        t.Fatalf("unexpected sudo args: %s", string(data))
    }

    // marker file should exist
    marker := filepath.Join(tmp, "solve_permissions_tester.group")
    b, err := ioutil.ReadFile(marker)
    if err != nil {
        t.Fatalf("marker missing: %v", err)
    }
    if strings.TrimSpace(string(b)) != "dialout" {
        t.Fatalf("marker content wrong: %s", string(b))
    }
}

func TestRun_AlreadyInGroup_does_nothing(t *testing.T) {
    tmp := t.TempDir()

    // fake stat: print 'dialout'
    writeScript(t, tmp, "stat", "#!/bin/sh\necho dialout\n")

    // fake id: include dialout
    writeScript(t, tmp, "id", "#!/bin/sh\necho users dialout\n")

    // fake sudo: should not be called; but create it to detect calls
    sudoRecord := filepath.Join(tmp, "sudo_args.txt")
    sudoScript := "#!/bin/sh\nprintf '%s ' \"$@\" > \"" + sudoRecord + "\"\nexit 0\n"
    writeScript(t, tmp, "sudo", sudoScript)

    oldPath := os.Getenv("PATH")
    defer os.Setenv("PATH", oldPath)
    os.Setenv("PATH", tmp+string(os.PathListSeparator)+oldPath)

    dev := filepath.Join(tmp, "ttyACM0")
    if err := ioutil.WriteFile(dev, []byte("device"), 0644); err != nil {
        t.Fatalf("make dev: %v", err)
    }

    os.Setenv("SOLVE_DEVICE", dev)
    os.Unsetenv("SOLVE_FROM_NUSHELL")
    os.Setenv("SUDO_USER", "tester")

    if err := run(); err != nil {
        t.Fatalf("run failed: %v", err)
    }

    if _, err := os.Stat(sudoRecord); !os.IsNotExist(err) {
        t.Fatalf("sudo should not have been called, record exists")
    }
}

// Test the compiled binary execution path not required; we exercise run()
// directly to avoid forking a new process.
