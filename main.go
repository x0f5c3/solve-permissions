package main

import (
    "fmt"
    "io/ioutil"
    "os"
    "os/exec"
    "path/filepath"
    "strings"
    "strconv"

    "github.com/sirupsen/logrus"
    "github.com/spf13/cobra"
)

var (
    deviceFlag string
)

func main() {
    rootCmd := &cobra.Command{
        Use:   "solve-permissions",
        Short: "Give a user access to a serial device group",
        Run: func(cmd *cobra.Command, args []string) {
            if err := run(); err != nil {
                logrus.Fatalf("error: %v", err)
            }
        },
    }

    rootCmd.Flags().StringVarP(&deviceFlag, "device", "d", "", "serial device (e.g. /dev/ttyACM0)")

    if err := rootCmd.Execute(); err != nil {
        os.Exit(1)
    }
}

func run() error {
    // Logging
    logrus.SetFormatter(&logrus.TextFormatter{FullTimestamp: true})

    // Determine device: flag -> env SOLVE_DEVICE -> interactive prompt -> default
    dev := deviceFlag
    if dev == "" {
        dev = os.Getenv("SOLVE_DEVICE")
    }
    if dev == "" {
        // interactive selection only when stdin is a terminal
        if isTerminal(os.Stdin.Fd()) {
            // discover candidate devices
            devices := findDevices()
            if len(devices) == 0 {
                dev = "/dev/ttyACM0"
            } else if len(devices) == 1 {
                dev = devices[0]
            } else {
                choice, err := selectDevice(devices)
                if err != nil {
                    return err
                }
                dev = choice
            }
        } else {
            dev = "/dev/ttyACM0"
        }
    }

    logrus.Infof("Using device: %s", dev)

    if _, err := os.Stat(dev); err != nil {
        return fmt.Errorf("device '%s' not found: %w", dev, err)
    }

    // Determine user
    user := os.Getenv("SUDO_USER")
    if user == "" {
        user = os.Getenv("USER")
    }
    if user == "" {
        return fmt.Errorf("could not determine user (SUDO_USER/USER)")
    }
    logrus.Infof("Target user: %s", user)

    // Get group of device
    out, err := exec.Command("stat", "-c", "%G", dev).Output()
    if err != nil {
        return fmt.Errorf("unable to stat device group: %w", err)
    }
    group := strings.TrimSpace(string(out))
    if group == "" {
        return fmt.Errorf("could not determine group for %s", dev)
    }
    logrus.Infof("Device group: %s", group)

    // Check membership
    idOut, err := exec.Command("id", "-nG", user).Output()
    if err != nil {
        return fmt.Errorf("unable to check groups for user %s: %w", user, err)
    }
    groups := strings.Fields(string(idOut))
    for _, g := range groups {
        if g == group {
            logrus.Infof("%s is already in group '%s' — nothing to do.", user, group)
            return nil
        }
    }

    // Add user to group using sudo usermod -a -G
    cmd := exec.Command("sudo", "usermod", "-a", "-G", group, user)
    cmd.Stdout = os.Stdout
    cmd.Stderr = os.Stderr
    if err := cmd.Run(); err != nil {
        return fmt.Errorf("failed to add %s to %s: %w", user, group, err)
    }

    logrus.Infof("Added %s to %s", user, group)

    // If called from another shell (e.g., nushell wrapper), write marker
    if os.Getenv("SOLVE_FROM_NUSHELL") != "" {
        runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
        if runtimeDir == "" {
            runtimeDir = "/tmp"
        }
        tmpfile := filepath.Join(runtimeDir, fmt.Sprintf("solve_permissions_%s.group", user))
        if err := ioutil.WriteFile(tmpfile, []byte(group), 0600); err != nil {
            return fmt.Errorf("failed to write marker file: %w", err)
        }
        fmt.Printf("SOLVE_GROUP_ADDED:%s\n", group)
        return nil
    }

    // Inform the user to relogin or run newgrp in their shell. We don't attempt
    // to change the caller's group ourselves because a child process cannot
    // affect the parent's group.
    logrus.Infof("Added %s to %s", user, group)
    fmt.Println("relogin or newgrp")
    return nil
}

func findDevices() []string {
    patterns := []string{"/dev/ttyACM*", "/dev/ttyUSB*", "/dev/serial/by-id/*"}
    seen := map[string]struct{}{}
    var out []string
    for _, p := range patterns {
        matches, _ := filepath.Glob(p)
        for _, m := range matches {
            if _, ok := seen[m]; ok {
                continue
            }
            seen[m] = struct{}{}
            out = append(out, m)
        }
    }
    return out
}

func selectDevice(devices []string) (string, error) {
    // simple numbered prompt selection using stdlib to avoid heavy UI deps
    fmt.Println("Select serial device:")
    for i, d := range devices {
        fmt.Printf("%d) %s\n", i+1, d)
    }
    fmt.Printf("Enter number [1-%d]: ", len(devices))
    var input string
    if _, err := fmt.Fscanln(os.Stdin, &input); err != nil {
        return "", err
    }
    input = strings.TrimSpace(input)
    if input == "" {
        return "", fmt.Errorf("no selection made")
    }
    idx, err := strconv.Atoi(input)
    if err != nil {
        return "", err
    }
    if idx < 1 || idx > len(devices) {
        return "", fmt.Errorf("selection out of range")
    }
    return devices[idx-1], nil
}

// isTerminal reports whether the file descriptor is a terminal.
func isTerminal(fd uintptr) bool {
    // lightweight approach: check TERM and if stdin is piped
    fi, err := os.Stdin.Stat()
    if err != nil {
        return false
    }
    return (fi.Mode() & os.ModeCharDevice) != 0
}
