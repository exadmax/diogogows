package main

import (
	"golang.org/x/sys/windows"
	"os"
	"unsafe"
)

const transferNonblock = 0

// Use directory handles for both names and leave ReplaceIfExists clear.
func renameNoReplace(a *os.File, from string, b *os.File, to string) error {
	name, err := windows.NewNTUnicodeString(from)
	if err != nil {
		return err
	}
	oa := windows.OBJECT_ATTRIBUTES{RootDirectory: windows.Handle(a.Fd()), ObjectName: name, Attributes: windows.OBJ_CASE_INSENSITIVE}
	oa.Length = uint32(unsafe.Sizeof(oa))
	var h windows.Handle
	var ioStatus windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&h, windows.DELETE, &oa, &ioStatus, nil, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN, windows.FILE_OPEN_REPARSE_POINT|windows.FILE_OPEN_FOR_BACKUP_INTENT, 0, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	chars, err := windows.UTF16FromString(to)
	if err != nil {
		return err
	}
	type renameInfo struct {
		Replace   uint32
		Directory windows.Handle
		Length    uint32
		Name      [1]uint16
	}
	offset := unsafe.Offsetof(renameInfo{}.Name)
	size := len(chars[:len(chars)-1]) * 2
	buf := make([]byte, int(offset)+size+int(unsafe.Sizeof(renameInfo{})))
	info := (*renameInfo)(unsafe.Pointer(&buf[0]))
	info.Directory = windows.Handle(b.Fd())
	info.Length = uint32(size)
	copy(unsafe.Slice(&info.Name[0], size/2), chars)
	err = windows.NtSetInformationFile(h, &ioStatus, &buf[0], uint32(int(offset)+size), windows.FileRenameInformation)
	if err == windows.STATUS_OBJECT_NAME_COLLISION {
		return os.ErrExist
	}
	return err
}
