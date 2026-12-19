// Minimal PID 1 for the offline cold migration test. No network or host shares.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func main() {
	if os.Getpid() != 1 {
		panic("run only as PID 1 in the test initramfs")
	}
	defer syscall.Reboot(syscall.LINUX_REBOOT_CMD_POWER_OFF)
	for _, fs := range [][2]string{{"proc", "/proc"}, {"sysfs", "/sys"}, {"devtmpfs", "/dev"}, {"tmpfs", "/tmp"}} {
		os.Mkdir(fs[1], 0755)
		if err := syscall.Mount(fs[0], fs[1], fs[0], 0, ""); err != nil {
			fmt.Println("mount", fs, err)
			return
		}
	}
	os.Mkdir("/root", 0700)
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("HOSTBOOT %s", boot)
	cmd := exec.Command("/test", "-test.run", "^TestColdMigrationExternalHost$", "-test.v", "-test.timeout=6m")
	cmd.Env = []string{"HOME=/root", "USER=root", "GOMAXPROCS=2", "CCBOX_TEST_INITRAMFS=1"}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err = cmd.Run(); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("HOST_SUCCESS")
}
