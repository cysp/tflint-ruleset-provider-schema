package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"

	tfjson "github.com/hashicorp/terraform-json"
)

func loadProviderSchemas(root string) (*tfjson.ProviderSchemas, error) {
	cmd := exec.Command("terraform", "providers", "schema", "-json", "-no-color") //nolint:noctx // TFLint does not expose an inspection context.
	cmd.Dir = root

	data, err := cmd.Output()
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			return nil, fmt.Errorf("terraform providers schema -json in %s: %w\n%s", root, err, exit.Stderr)
		}

		return nil, fmt.Errorf("terraform providers schema -json in %s: %w", root, err)
	}

	var schemas tfjson.ProviderSchemas

	err = json.Unmarshal(data, &schemas)
	if err != nil {
		return nil, fmt.Errorf("decoding Terraform provider schemas in %s: %w", root, err)
	}

	return &schemas, nil
}
