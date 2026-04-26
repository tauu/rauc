package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"rauc"

	"github.com/godbus/dbus/v5"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: rauc-example [command] [args...]")
		fmt.Println("Commands:")
		fmt.Println("  install <bundle>        - Install a bundle")
		fmt.Println("  install-legacy <bundle> - Install a bundle (deprecated API)")
		fmt.Println("  status                  - Show slot status")
		fmt.Println("  info <bundle>           - Show bundle info (deprecated API)")
		fmt.Println("  inspect <bundle>        - Inspect a bundle")
		fmt.Println("  mark <state> <slot>     - Mark a slot (state: good, bad, active)")
		fmt.Println("  primary                 - Get the primary slot")
		fmt.Println("  poll                    - Trigger poller")
		fmt.Println("  properties              - Show all installer properties")
		os.Exit(1)
	}

	command := os.Args[1]

	conn, err := dbus.SystemBus()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to connect to system bus: %v\n", err)
		os.Exit(1)
	}
	defer conn.Close()

	client := rauc.NewClient(conn)

	switch command {
	case "status":
		statusCmd(client)
	case "install":
		if len(os.Args) < 3 {
			fmt.Println("Usage: rauc-example install <bundle>")
			os.Exit(1)
		}
		installCmd(client, os.Args[2])
	case "install-legacy":
		if len(os.Args) < 3 {
			fmt.Println("Usage: rauc-example install-legacy <bundle>")
			os.Exit(1)
		}
		err := client.Install(os.Args[2])
		if err != nil {
			fmt.Fprintf(os.Stderr, "Install failed: %v\n", err)
		} else {
			fmt.Println("Installation triggered (legacy).")
		}
	case "info":
		if len(os.Args) < 3 {
			fmt.Println("Usage: rauc-example info <bundle>")
			os.Exit(1)
		}
		comp, ver, err := client.Info(os.Args[2])
		if err != nil {
			fmt.Fprintf(os.Stderr, "Info failed: %v\n", err)
		} else {
			fmt.Printf("Compatible: %s\nVersion: %s\n", comp, ver)
		}
	case "inspect":
		if len(os.Args) < 3 {
			fmt.Println("Usage: rauc-example inspect <bundle>")
			os.Exit(1)
		}
		info, err := client.InspectBundle(os.Args[2], nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Inspect failed: %v\n", err)
		} else {
			fmt.Println("Bundle Info:")
			for k, v := range info {
				fmt.Printf("  %s: %v\n", k, v.Value())
			}
		}
	case "mark":
		if len(os.Args) < 4 {
			fmt.Println("Usage: rauc-example mark <state> <slot>")
			os.Exit(1)
		}
		slotName, message, err := client.Mark(os.Args[2], os.Args[3])
		if err != nil {
			fmt.Fprintf(os.Stderr, "Mark failed: %v\n", err)
		} else {
			fmt.Printf("Mark successful.\nSlot: %s\nMessage: %s\n", slotName, message)
		}
	case "primary":
		primary, err := client.GetPrimary()
		if err != nil {
			fmt.Fprintf(os.Stderr, "GetPrimary failed: %v\n", err)
		} else {
			fmt.Printf("Primary slot: %s\n", primary)
		}
	case "poll":
		err := client.Poll()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Poll failed: %v\n", err)
		} else {
			fmt.Println("Poll triggered successfully.")
		}
	case "properties":
		op, _ := client.GetOperation()
		le, _ := client.GetLastError()
		comp, _ := client.GetCompatible()
		ver, _ := client.GetVariant()
		bs, _ := client.GetBootSlot()
		prog, _ := client.GetProgress()

		fmt.Printf("Operation:  %s\n", op)
		fmt.Printf("LastError:  %s\n", le)
		fmt.Printf("Compatible: %s\n", comp)
		fmt.Printf("Variant:    %s\n", ver)
		fmt.Printf("BootSlot:   %s\n", bs)
		fmt.Printf("Progress:   %d%% - %s\n", prog.Percentage, prog.Message)

		nextPoll, _ := client.GetNextPoll()
		fmt.Printf("NextPoll:   %d\n", nextPoll)
	default:
		fmt.Printf("Unknown command: %s\n", command)
		os.Exit(1)
	}
}

func statusCmd(client *rauc.Client) {
	slots, err := client.GetSlotStatus()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get slot status: %v\n", err)
		os.Exit(1)
	}

	for _, slot := range slots {
		fmt.Printf("Slot: %s\n", slot.SlotName)
		for k, v := range slot.Status {
			fmt.Printf("  %s: %v\n", k, v.Value())
		}
		fmt.Println()
	}
}

func installCmd(client *rauc.Client, bundlePath string) {
	fmt.Printf("Installation of %s started...\n", bundlePath)

	progressChan := make(chan rauc.Progress, 10)

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)

	done := make(chan struct{})
	var result int32
	var lastErr string
	var err error

	go func() {
		result, lastErr, err = client.InstallBundleWithProgress(bundlePath, nil, progressChan)
		close(progressChan)
		close(done)
	}()

	for {
		select {
		case p, ok := <-progressChan:
			if ok {
				fmt.Printf("Progress: %d%% - %s\n", p.Percentage, p.Message)
			}
		case <-sigs:
			fmt.Println("\nReceived interrupt. Exiting listener...")
			os.Exit(1)
		case <-done:
			if err != nil {
				fmt.Fprintf(os.Stderr, "Installation failed to complete: %v\n", err)
				os.Exit(1)
			}
			if result == 0 {
				fmt.Println("Installation completed successfully.")
				return
			} else {
				if lastErr != "" {
					fmt.Printf("Installation failed with code %d. Error: %s\n", result, lastErr)
				} else {
					fmt.Printf("Installation failed with code %d.\n", result)
				}
				os.Exit(1)
			}
		}
	}
}
