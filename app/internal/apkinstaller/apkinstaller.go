// Package apkinstaller hands a downloaded update to the Android installer.
package apkinstaller

import (
	"context"
	"errors"
	"runtime"

	"github.com/egoist/mygo"
)

func Install(ctx context.Context, apkPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if runtime.GOOS != "android" {
		return errors.New("仅 Android 支持安装 APK")
	}
	return mygo.Native("apkinstaller").Call(ctx, "install", map[string]any{"path": apkPath}, nil)
}
