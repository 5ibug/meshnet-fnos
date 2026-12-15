package main

import "syscall"

// childAttr 返回子进程属性：守护进程退出（包括被强制结束）时子进程收到 SIGTERM；uid >= 0 时以该用户运行。
func childAttr(uid, gid int) *syscall.SysProcAttr {
	a := &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	if uid >= 0 {
		a.Credential = &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: []uint32{uint32(gid)}}
	}
	return a
}

// detach 让守护进程脱离 cmd/main 的会话（应用中心结束脚本时不影响它）。
func detach() { syscall.Setsid() }
