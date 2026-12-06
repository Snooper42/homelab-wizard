package main

import (
	"testing"
)

func TestUpgradeCheckOutsideACheckout(t *testing.T) {
	a, _ := testApp(t)
	if _, err := a.UpgradeCheck(true); err == nil {
		t.Fatal("an upgrade check of a folder that is not a checkout")
	}
	if a.appRepo() != repo && repo != "" {
		t.Fatal("appRepo")
	}
}
