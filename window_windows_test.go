package main

import (
	"golang.org/x/sys/windows"
	"testing"
)

func TestInstancePerSession(t *testing.T) {
	name := `Local\Qiping.Window.Test.` + t.Name()
	owner, err := instanceLock(name)
	if err != nil || owner == 0 {
		t.Fatal(err)
	}
	second, err := instanceLock(name)
	if err != nil || second != 0 {
		t.Fatal("second instance acquired", err)
	}
	windows.CloseHandle(owner)
	third, err := instanceLock(name)
	if err != nil || third == 0 {
		t.Fatal("cannot reopen", err)
	}
	windows.CloseHandle(third)
}
