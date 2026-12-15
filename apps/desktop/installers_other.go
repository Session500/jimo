//go:build !darwin || ios

package main

func installedMacActions(string) *installerActions { return nil }
