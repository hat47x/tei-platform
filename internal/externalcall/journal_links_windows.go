package externalcall

import (
	"fmt"
	"os"
	"syscall"
)

func requireSingleJournalLink(file *os.File) error {
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &info); err != nil {
		return err
	}
	if info.NumberOfLinks != 1 || info.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return fmt.Errorf("journal must be a regular file with exactly one hard link")
	}
	return nil
}
