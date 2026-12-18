package coldmove

import "golang.org/x/sys/unix"

func Publish(from, to string) error {
	return unix.RenamexNp(from, to, unix.RENAME_EXCL)
}
