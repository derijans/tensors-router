package backendsettings

import (
	"fmt"

	"tensors-router/internal/config"
	"tensors-router/internal/kobold"
	"tensors-router/internal/native"
)

func Check(effective config.Config) error {
	if err := effective.CheckManagedBackends(); err != nil {
		return err
	}
	if err := kobold.RejectForbiddenLaunchArgs(effective.Kobold.ExtraArgs); err != nil {
		return fmt.Errorf("kobold.%w", err)
	}
	if err := native.RejectSDCPPReservedArgs(effective.SDCPP.ExtraArgs); err != nil {
		return fmt.Errorf("sdcpp.%w", err)
	}
	return rejectSecretArguments(effective)
}
