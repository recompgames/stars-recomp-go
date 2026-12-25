package ui

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"syscall"
)

// The common troubles of the disk and the network. Windows has numbers of its own for the network.
var troubles = []struct {
	errs []error
	text string
}{
	{[]error{fs.ErrNotExist}, "there is no such file or folder"},
	{[]error{fs.ErrPermission}, "this file or folder may not be used"},
	{[]error{syscall.ENOSPC, syscall.Errno(112)}, "the disk is full"},
	{[]error{syscall.ECONNREFUSED, syscall.Errno(10061)}, "nobody answers at this address"},
	{[]error{syscall.EHOSTUNREACH, syscall.ENETUNREACH, syscall.Errno(10065), syscall.Errno(10051)}, "there is no way to this address"},
	{[]error{os.ErrDeadlineExceeded, context.DeadlineExceeded, syscall.ETIMEDOUT, syscall.Errno(10060)}, "there was no answer in time"},
	{[]error{io.EOF, io.ErrUnexpectedEOF, net.ErrClosed, syscall.ECONNRESET, syscall.EPIPE, syscall.Errno(10054)}, "the other side has ended the connection"},
}

// inWords says in words what has gone wrong. The text of the system follows in brackets.
func inWords(err error) string {
	for _, t := range troubles {
		for _, e := range t.errs {
			if errors.Is(err, e) {
				return t.text + " (" + err.Error() + ")"
			}
		}
	}
	var name *net.DNSError
	if errors.As(err, &name) {
		return "this address is not known (" + err.Error() + ")"
	}
	return err.Error()
}
