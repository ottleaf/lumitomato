//go:build windows

package app

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

const winToastAppID = "LumiTomato.App"

var (
	winToastOnce sync.Once
	winToastErr  error
)

func escapeXML(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}

func psSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func ensureWinToastIdentity(appName string, iconPNG []byte) error {
	winToastOnce.Do(func() {
		dir, err := os.UserConfigDir()
		if err != nil {
			winToastErr = fmt.Errorf("resolve config dir: %w", err)
			return
		}
		dataDir := filepath.Join(dir, "tomato-clock-go")
		if err := os.MkdirAll(dataDir, 0o755); err != nil {
			winToastErr = fmt.Errorf("mkdir app data: %w", err)
			return
		}

		iconPath := ""
		if len(iconPNG) > 0 {
			iconPath = filepath.Join(dataDir, "notify_icon.png")
			if err := os.WriteFile(iconPath, iconPNG, 0o600); err != nil {
				log.Printf("notify: failed to write toast icon: %v", err)
				iconPath = ""
			}
		}

		regKey := `HKCU:\Software\Classes\AppUserModelId\` + winToastAppID
		var sb strings.Builder
		sb.WriteString("if (!(Test-Path ")
		sb.WriteString(psSingleQuote(regKey))
		sb.WriteString(")) { New-Item -Path ")
		sb.WriteString(psSingleQuote(regKey))
		sb.WriteString(" -Force | Out-Null }; ")
		sb.WriteString("Set-ItemProperty -Path ")
		sb.WriteString(psSingleQuote(regKey))
		sb.WriteString(" -Name 'DisplayName' -Value ")
		sb.WriteString(psSingleQuote(appName))
		sb.WriteString(" -Force")
		if iconPath != "" {
			sb.WriteString("; Set-ItemProperty -Path ")
			sb.WriteString(psSingleQuote(regKey))
			sb.WriteString(" -Name 'IconUri' -Value ")
			sb.WriteString(psSingleQuote(iconPath))
			sb.WriteString(" -Force")
		}

		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", sb.String())
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if out, err := cmd.CombinedOutput(); err != nil {
			winToastErr = fmt.Errorf("register AppUserModelId: %w (%s)", err, strings.TrimSpace(string(out)))
		}
	})
	return winToastErr
}

func showPlatformNotification(appName, title, body string, iconPNG []byte) error {
	if err := ensureWinToastIdentity(appName, iconPNG); err != nil {
		return err
	}

	var textNodes string
	if strings.TrimSpace(title) == "" {
		textNodes = fmt.Sprintf(`<text>%s</text>`, escapeXML(body))
	} else {
		textNodes = fmt.Sprintf(`<text>%s</text><text>%s</text>`, escapeXML(title), escapeXML(body))
	}
	xml := fmt.Sprintf(
		`<toast><visual><binding template="ToastGeneric">%s</binding></visual></toast>`,
		textNodes,
	)

	script := fmt.Sprintf(
		`$null = [Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime]; `+
			`$null = [Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime]; `+
			`$doc = New-Object Windows.Data.Xml.Dom.XmlDocument; `+
			`$doc.LoadXml(%s); `+
			`$toast = New-Object Windows.UI.Notifications.ToastNotification $doc; `+
			`[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier(%s).Show($toast)`,
		psSingleQuote(xml),
		psSingleQuote(winToastAppID),
	)

	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("winrt toast: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
