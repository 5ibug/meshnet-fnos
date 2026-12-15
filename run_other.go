//go:build !linux

package main

import "syscall"

// childAttr 只在 Linux（fnOS）上有意义；其他系统用于开发调试，不切换用户。
func childAttr(uid, gid int) *syscall.SysProcAttr { return nil }

func detach() {}
