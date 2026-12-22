//go:build !windows

package app

import "errors"

var errPlatformNotifyUnsupported = errors.New("platform toast not used on non-windows")

func showPlatformNotification(_, _, _ string, _ []byte) error {
	return errPlatformNotifyUnsupported
}
