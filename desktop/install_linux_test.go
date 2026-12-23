//go:build linux

package main

import "testing"

func TestInstallPlanPaquetSysteme(t *testing.T) {
	for _, exe := range []string{"/usr/bin/t2c-phantom", "/usr/lib/t2c-phantom/t2c-phantom", "/opt/t2c-phantom/t2c-phantom"} {
		if installPlan(exe) != nil {
			t.Errorf("%s : installé par un paquet, ne doit pas proposer de s'installer", exe)
		}
	}
	if installPlan("/tmp/t2c-phantom") == nil {
		t.Error("/tmp : doit proposer l'installation")
	}
}

func TestInstallPlanSnap(t *testing.T) {
	t.Setenv("SNAP", "/snap/t2c-phantom/1")
	if installPlan("/snap/t2c-phantom/1/T2C-Phantom") != nil {
		t.Error("snap : ne doit pas proposer de s'installer")
	}
}
