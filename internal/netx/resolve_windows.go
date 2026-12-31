package netx

import (
	"context"
	"errors"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// domainJoined reports membership in an Active Directory domain. Such a PC
// needs the DNS servers of the domain to log in.
func domainJoined() bool {
	var name *uint16
	var status uint32
	if windows.NetGetJoinInformation(nil, &name, &status) != nil {
		return false
	}
	_ = windows.NetApiBufferFree((*byte)(unsafe.Pointer(name)))
	return status == windows.NetSetupDomainName
}

// dnsQueryBypassCache is DNS_QUERY_BYPASS_CACHE (windns.h).
// https://learn.microsoft.com/en-us/windows/win32/dns/dns-constants
const dnsQueryBypassCache = 0x8

// resolveFresh asks the configured DNS servers through the Windows resolver
// without using its cache. "No such name" and "no records" are answers: the
// resolver works.
func resolveFresh(ctx context.Context, host string) error {
	done := make(chan error, 1)
	go func() {
		var rec *windows.DNSRecord
		err := windows.DnsQuery(host, windows.DNS_TYPE_A, dnsQueryBypassCache, nil, &rec, nil)
		if rec != nil {
			windows.DnsRecordListFree(rec, 1)
		}
		var en syscall.Errno
		if errors.As(err, &en) && (en == windows.DNS_ERROR_RCODE_NAME_ERROR || en == windows.DNS_INFO_NO_RECORDS) {
			err = nil
		}
		done <- err
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-done:
		return err
	}
}
