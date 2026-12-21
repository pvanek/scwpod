package core

import (
	"context"
	"fmt"

	container "github.com/scaleway/scaleway-sdk-go/api/container/v1"
	instance "github.com/scaleway/scaleway-sdk-go/api/instance/v1"
	rdb "github.com/scaleway/scaleway-sdk-go/api/rdb/v1"
	"github.com/scaleway/scaleway-sdk-go/scw"
)

// Actions change resources. Each needs a write permission set (see
// Permissions.Can); the API refuses them otherwise.

// RestartContainer redeploys a Serverless Container, which replaces its
// running instances.
func (s *Service) RestartContainer(ctx context.Context, c Container) error {
	_, err := s.container.RedeployContainer(&container.RedeployContainerRequest{
		Region:      scw.Region(c.Region),
		ContainerID: c.ID,
	}, scw.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("restarting container %s: %w", c.Name, err)
	}
	return nil
}

// RestartDatabase restarts a Managed Database instance.
func (s *Service) RestartDatabase(ctx context.Context, d Database) error {
	_, err := s.rdb.RestartInstance(&rdb.RestartInstanceRequest{
		Region:     scw.Region(d.Region),
		InstanceID: d.ID,
	}, scw.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("restarting database %s: %w", d.Name, err)
	}
	return nil
}

// RestartInstance reboots a running Instance.
func (s *Service) RestartInstance(ctx context.Context, in Instance) error {
	_, err := s.instance.ServerAction(&instance.ServerActionRequest{
		Zone:     scw.Zone(in.Zone),
		ServerID: in.ID,
		Action:   instance.ServerActionReboot,
	}, scw.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("rebooting instance %s: %w", in.Name, err)
	}
	return nil
}
