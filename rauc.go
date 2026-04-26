package rauc

import (
	"fmt"

	"github.com/godbus/dbus/v5"
)

const (
	BusName            = "de.pengutronix.rauc"
	ObjectPath         = "/"
	InstallerInterface = "de.pengutronix.rauc.Installer"
	PollerInterface    = "de.pengutronix.rauc.Poller"
	DBusProperties     = "org.freedesktop.DBus.Properties"
)

// Client represents a RAUC D-Bus client.
type Client struct {
	conn *dbus.Conn
	obj  dbus.BusObject
}

// NewClient creates a new RAUC D-Bus client.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{
		conn: conn,
		obj:  conn.Object(BusName, ObjectPath),
	}
}

// SlotStatus represents the status of a specific slot.
type SlotStatus struct {
	SlotName string
	Status   map[string]dbus.Variant
}

// Progress represents the progress of an installation.
type Progress struct {
	Percentage   int32
	Message      string
	NestingDepth int32
}

// --- Installer Interface Methods ---

// InstallBundle triggers the installation of a bundle.
func (c *Client) InstallBundle(source string, args map[string]interface{}) error {
	dbusArgs := make(map[string]dbus.Variant)
	for k, v := range args {
		dbusArgs[k] = dbus.MakeVariant(v)
	}
	call := c.obj.Call(InstallerInterface+".InstallBundle", 0, source, dbusArgs)
	return call.Err
}

// InstallBundleWithProgress triggers the installation of a bundle and blocks until completed,
// reporting progress to the provided channel.
// Returns the result code (0 for success) and an error string if applicable.
func (c *Client) InstallBundleWithProgress(source string, args map[string]interface{}, progressChan chan<- Progress) (int32, string, error) {
	err := c.conn.AddMatchSignal(
		dbus.WithMatchInterface(InstallerInterface),
		dbus.WithMatchMember("Completed"),
	)
	if err != nil {
		return 0, "", fmt.Errorf("failed to add match for Completed signal: %w", err)
	}

	err = c.conn.AddMatchSignal(
		dbus.WithMatchInterface(DBusProperties),
		dbus.WithMatchMember("PropertiesChanged"),
	)
	if err != nil {
		return 0, "", fmt.Errorf("failed to add match for PropertiesChanged signal: %w", err)
	}

	sigChan := make(chan *dbus.Signal, 10)
	c.conn.Signal(sigChan)
	defer c.conn.RemoveSignal(sigChan)

	defer func() {
		_ = c.conn.RemoveMatchSignal(dbus.WithMatchInterface(InstallerInterface), dbus.WithMatchMember("Completed"))
		_ = c.conn.RemoveMatchSignal(dbus.WithMatchInterface(DBusProperties), dbus.WithMatchMember("PropertiesChanged"))
	}()

	err = c.InstallBundle(source, args)
	if err != nil {
		return 0, "", fmt.Errorf("failed to trigger InstallBundle: %w", err)
	}

	for v := range sigChan {
		if v.Name == InstallerInterface+".Completed" {
			if len(v.Body) > 0 {
				if result, ok := v.Body[0].(int32); ok {
					if result == 0 {
						return 0, "", nil
					}
					lastError, _ := c.GetLastError()
					return result, lastError, nil
				}
			}
			return -1, "", fmt.Errorf("completed signal with unknown body format")
		} else if v.Name == DBusProperties+".PropertiesChanged" {
			if len(v.Body) >= 2 {
				if iface, ok := v.Body[0].(string); ok && iface == InstallerInterface {
					if changedProps, ok := v.Body[1].(map[string]dbus.Variant); ok {
						if progressVar, ok := changedProps["Progress"]; ok {
							progressVal := progressVar.Value()
							if progressList, ok := progressVal.([]interface{}); ok && len(progressList) >= 2 {
								percentage, _ := progressList[0].(int32)
								message, _ := progressList[1].(string)
								depth := int32(0)
								if len(progressList) >= 3 {
									depth, _ = progressList[2].(int32)
								}
								if progressChan != nil {
									progressChan <- Progress{
										Percentage:   percentage,
										Message:      message,
										NestingDepth: depth,
									}
								}
							}
						}
					}
				}
			}
		}
	}
	return -1, "", fmt.Errorf("signal channel closed unexpectedly")
}

// Install triggers the installation of a bundle (deprecated, use InstallBundle).
func (c *Client) Install(source string) error {
	call := c.obj.Call(InstallerInterface+".Install", 0, source)
	return call.Err
}

// Info provides bundle info (deprecated, use InspectBundle).
func (c *Client) Info(bundle string) (compatible string, version string, err error) {
	err = c.obj.Call(InstallerInterface+".Info", 0, bundle).Store(&compatible, &version)
	return
}

// InspectBundle provides bundle info.
func (c *Client) InspectBundle(source string, args map[string]interface{}) (map[string]dbus.Variant, error) {
	dbusArgs := make(map[string]dbus.Variant)
	for k, v := range args {
		dbusArgs[k] = dbus.MakeVariant(v)
	}
	var info map[string]dbus.Variant
	err := c.obj.Call(InstallerInterface+".InspectBundle", 0, source, dbusArgs).Store(&info)
	return info, err
}

// Mark keeps a slot bootable ("good"), makes it unbootable ("bad") or explicitly activates it ("active").
func (c *Client) Mark(state, slotIdentifier string) (slotName string, message string, err error) {
	err = c.obj.Call(InstallerInterface+".Mark", 0, state, slotIdentifier).Store(&slotName, &message)
	return
}

// GetSlotStatus returns the status of all slots.
func (c *Client) GetSlotStatus() ([]SlotStatus, error) {
	var slotStatusArray []struct {
		SlotName string
		Status   map[string]dbus.Variant
	}
	err := c.obj.Call(InstallerInterface+".GetSlotStatus", 0).Store(&slotStatusArray)
	if err != nil {
		return nil, err
	}
	res := make([]SlotStatus, len(slotStatusArray))
	for i, s := range slotStatusArray {
		res[i] = SlotStatus{
			SlotName: s.SlotName,
			Status:   s.Status,
		}
	}
	return res, nil
}

// GetPrimary gets the current primary slot.
func (c *Client) GetPrimary() (string, error) {
	var primary string
	err := c.obj.Call(InstallerInterface+".GetPrimary", 0).Store(&primary)
	return primary, err
}

// --- Poller Interface Methods ---

// Poll schedules a poll of the configured URL to happen soon.
func (c *Client) Poll() error {
	call := c.obj.Call(PollerInterface+".Poll", 0)
	return call.Err
}

// --- Properties ---

func (c *Client) getProperty(iface, name string) (dbus.Variant, error) {
	var v dbus.Variant
	err := c.obj.Call(DBusProperties+".Get", 0, iface, name).Store(&v)
	return v, err
}

// GetOperation gets the current operation RAUC performs (idle or installing).
func (c *Client) GetOperation() (string, error) {
	v, err := c.getProperty(InstallerInterface, "Operation")
	if err != nil {
		return "", err
	}
	return v.Value().(string), nil
}

// GetLastError holds the last message of the last error that occurred.
func (c *Client) GetLastError() (string, error) {
	v, err := c.getProperty(InstallerInterface, "LastError")
	if err != nil {
		return "", err
	}
	return v.Value().(string), nil
}

// GetProgress gets the installation progress information.
func (c *Client) GetProgress() (Progress, error) {
	v, err := c.getProperty(InstallerInterface, "Progress")
	if err != nil {
		return Progress{}, err
	}

	if progressList, ok := v.Value().([]interface{}); ok && len(progressList) == 3 {
		return Progress{
			Percentage:   progressList[0].(int32),
			Message:      progressList[1].(string),
			NestingDepth: progressList[2].(int32),
		}, nil
	}
	return Progress{}, fmt.Errorf("invalid progress format: %v", v.Value())
}

// GetCompatible represents the system's compatible.
func (c *Client) GetCompatible() (string, error) {
	v, err := c.getProperty(InstallerInterface, "Compatible")
	if err != nil {
		return "", err
	}
	return v.Value().(string), nil
}

// GetVariant represents the system's variant.
func (c *Client) GetVariant() (string, error) {
	v, err := c.getProperty(InstallerInterface, "Variant")
	if err != nil {
		return "", err
	}
	return v.Value().(string), nil
}

// GetBootSlot returns information RAUC uses to identify the booted slot.
func (c *Client) GetBootSlot() (string, error) {
	v, err := c.getProperty(InstallerInterface, "BootSlot")
	if err != nil {
		return "", err
	}
	return v.Value().(string), nil
}

// GetNextPoll gets the NextPoll property from Poller interface.
func (c *Client) GetNextPoll() (int64, error) {
	v, err := c.getProperty(PollerInterface, "NextPoll")
	if err != nil {
		return 0, err
	}
	return v.Value().(int64), nil
}

// GetPollerStatus gets the Status property from Poller interface.
func (c *Client) GetPollerStatus() (map[string]dbus.Variant, error) {
	v, err := c.getProperty(PollerInterface, "Status")
	if err != nil {
		return nil, err
	}
	return v.Value().(map[string]dbus.Variant), nil
}
