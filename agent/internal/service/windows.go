//go:build windows

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// InstallDir is where the agent copies itself for the service.
func InstallDir(string) string {
	pf := os.Getenv("ProgramFiles")
	if pf == "" {
		pf = `C:\Program Files`
	}
	return filepath.Join(pf, DisplayName)
}

// ExeName is the agent's file name on this platform.
const ExeName = "hamstr-agent.exe"

var errNotAdmin = errors.New("installing a Windows service needs administrator rights: open PowerShell with \"Run as administrator\" and run the command again")

// Preflight checks for administrator rights before anything is copied.
func Preflight() error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errNotAdmin
	}
	return nil
}

// Install creates the Windows service, set to start automatically and to
// restart after a failure, and starts it. The service runs as Local System,
// so it is given the config folder of the user who installed it.
func Install(s Spec) (string, error) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return "", errNotAdmin
	}
	m, err := mgr.Connect()
	if err != nil {
		return "", err
	}
	defer m.Disconnect()

	if old, err := m.OpenService(WindowsName); err == nil {
		stop(old)
		_ = old.Delete()
		old.Close()
		waitDeleted(m)
	}

	sv, err := m.CreateService(WindowsName, s.Exe, mgr.Config{
		DisplayName:      DisplayName,
		Description:      Description,
		StartType:        mgr.StartAutomatic,
		DelayedAutoStart: true,
	}, s.Args()...)
	if err != nil {
		return "", fmt.Errorf("create service: %w", err)
	}
	defer sv.Close()
	_ = sv.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: time.Minute},
		{Type: mgr.ServiceRestart, Delay: 5 * time.Minute},
		{Type: mgr.ServiceRestart, Delay: 15 * time.Minute},
	}, uint32((24 * time.Hour).Seconds()))
	if err := sv.Start(); err != nil {
		return "", fmt.Errorf("start service: %w", err)
	}
	return "It starts automatically when Windows starts, even before you sign in.", nil
}

func stop(s *mgr.Service) {
	if st, err := s.Control(svc.Stop); err == nil {
		for i := 0; i < 30 && st.State != svc.Stopped; i++ {
			time.Sleep(time.Second)
			if st, err = s.Query(); err != nil {
				return
			}
		}
	}
}

func waitDeleted(m *mgr.Mgr) {
	for range 30 {
		s, err := m.OpenService(WindowsName)
		if err != nil {
			return
		}
		s.Close()
		time.Sleep(time.Second)
	}
}

// Uninstall stops and removes the service.
func Uninstall() error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errNotAdmin
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(WindowsName)
	if err != nil {
		return nil // not installed
	}
	defer s.Close()
	stop(s)
	return s.Delete()
}

// Status reports whether the service is installed and running.
func Status() (State, error) {
	m, err := mgr.ConnectRemote("") // read-only access is enough
	if err != nil {
		return NotInstalled, err
	}
	defer m.Disconnect()
	h, err := windows.OpenService(m.Handle, windows.StringToUTF16Ptr(WindowsName), windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return NotInstalled, nil
	}
	s := &mgr.Service{Name: WindowsName, Handle: h}
	defer s.Close()
	st, err := s.Query()
	if err != nil {
		return Stopped, nil
	}
	if st.State == svc.Running {
		return Running, nil
	}
	return Stopped, nil
}

// RunningAsService reports whether Windows started this process as a service.
func RunningAsService() bool {
	ok, err := svc.IsWindowsService()
	return err == nil && ok
}

// RunService runs fn under the Windows service manager until Windows asks
// the service to stop.
func RunService(fn func(ctx context.Context) error) error {
	return svc.Run(WindowsName, handler{fn})
}

type handler struct {
	fn func(ctx context.Context) error
}

func (h handler) Execute(_ []string, req <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- h.fn(ctx) }()
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}

	for {
		select {
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
				<-done
				return false, 0
			}
		case err := <-done:
			cancel()
			if err != nil {
				return true, 1 // lets the recovery actions restart us
			}
			return false, 0
		}
	}
}
