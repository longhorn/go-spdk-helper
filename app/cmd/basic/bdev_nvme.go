package basic

import (
	"context"
	"fmt"

	"github.com/sirupsen/logrus"
	"github.com/urfave/cli/v3"

	"github.com/longhorn/go-spdk-helper/pkg/spdk/client"
	spdktypes "github.com/longhorn/go-spdk-helper/pkg/spdk/types"
	"github.com/longhorn/go-spdk-helper/pkg/types"
	"github.com/longhorn/go-spdk-helper/pkg/util"
)

func BdevNvmeCmd() *cli.Command {
	return &cli.Command{
		Name:    "bdev-nvme",
		Aliases: []string{"nvme"},
		Commands: []*cli.Command{
			BdevNvmeAttachControllerCmd(),
			BdevNvmeDetachControllerCmd(),
			BdevNvmeResetControllerCmd(),
			BdevNvmeGetControllersCmd(),
			BdevNvmeGetIoPathsCmd(),
			BdevNvmeGetCmd(),
			BdevNvmeSetOptionsCmd(),
		},
	}
}

func BdevNvmeAttachControllerCmd() *cli.Command {
	return &cli.Command{
		Name:  "controller-attach",
		Usage: "attach a nvme controller to the current host: attach-controller --name <CONTROLLER NAME> --subnqn <SUBSYSTEM NQN> --traddr <IP ADDRESS> --trsvcid <PORT NUMBER>",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:     "name",
				Usage:    "Name of the NVMe controller, prefix for each bdev name",
				Required: true,
			},
			&cli.StringFlag{
				Name:  "subnqn",
				Usage: "NVMe-oF target subnqn. It can be the nvmf subsystem nqn",
			},
			&cli.StringFlag{
				Name:     "traddr",
				Usage:    "NVMe-oF target address: a ip or BDF",
				Required: true,
			},
			&cli.StringFlag{
				Name:  "trsvcid",
				Usage: "NVMe-oF target trsvcid: a port number",
			},
			&cli.StringFlag{
				Name:  "trtype",
				Usage: "NVMe-oF target trtype: \"tcp\", \"rdma\" or \"pcie\"",
				Value: string(spdktypes.NvmeTransportTypeTCP),
			},
			&cli.StringFlag{
				Name:  "adrfam",
				Usage: "NVMe-oF target adrfam: \"ipv4\", \"ipv6\", \"ib\", \"fc\", \"intra_host\"",
				Value: string(spdktypes.NvmeAddressFamilyIPv4),
			},
			&cli.IntFlag{
				Name:  "ctrlr-loss-timeout-sec",
				Usage: "NVMe-oF controller loss timeout in seconds for error cases",
				Value: types.DefaultCtrlrLossTimeoutSec,
			},
			&cli.IntFlag{
				Name:  "reconnect-delay-sec",
				Usage: "NVMe-oF controller reconnect delay in seconds for error cases",
				Value: types.DefaultReconnectDelaySec,
			},
			&cli.IntFlag{
				Name:  "fast-io-fail-timeout-sec",
				Usage: "NVMe-oF controller fast I/O fail timeout in seconds for error cases",
				Value: types.DefaultFastIOFailTimeoutSec,
			},
			&cli.IntFlag{
				Name:  "keep_alive_timeout_ms",
				Usage: "NVMe-oF keep alive timeout in milliseconds",
				Value: types.DefaultKeepAliveTimeoutMs,
			},
			&cli.StringFlag{
				Name:  "multipath",
				Usage: "Multipathing behavior: disable, failover, multipath. Default is failover",
				Value: string(spdktypes.NvmeMultipathBehaviorFailover),
			},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := bdevNvmeAttachController(c); err != nil {
				logrus.WithError(err).Fatalf("Failed to run attach nvme controller command")
				return err
			}
			return nil
		},
	}
}

func bdevNvmeAttachController(c *cli.Command) error {
	spdkCli, err := client.NewClient(context.Background())
	if err != nil {
		return err
	}

	bdevNameList, err := spdkCli.BdevNvmeAttachController(c.String("name"), c.String("subnqn"),
		c.String("traddr"), c.String("trsvcid"),
		spdktypes.NvmeTransportType(c.String("trtype")), spdktypes.NvmeAddressFamily(c.String("adrfam")),
		int32(c.Int("ctrlr-loss-timeout-sec")), int32(c.Int("reconnect-delay-sec")), int32(c.Int("fast-io-fail-timeout-sec")),
		c.String("multipath"), "")
	if err != nil {
		return err
	}

	return util.PrintObject(bdevNameList)
}

func BdevNvmeDetachControllerCmd() *cli.Command {
	return &cli.Command{
		Name:  "controller-detach",
		Usage: "detach a nvme controller from the current host: detach-controller <CONTROLLER NAME>",
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := bdevNvmeDetachController(c); err != nil {
				logrus.WithError(err).Fatalf("Failed to run detach nvme controller command")
				return err
			}
			return nil
		},
	}
}

func bdevNvmeDetachController(c *cli.Command) error {
	spdkCli, err := client.NewClient(context.Background())
	if err != nil {
		return err
	}

	detached, err := spdkCli.BdevNvmeDetachController(c.Args().First())
	if err != nil {
		return err
	}

	return util.PrintObject(detached)
}

func BdevNvmeResetControllerCmd() *cli.Command {
	return &cli.Command{
		Name:  "controller-reset",
		Usage: "reset a nvme controller: controller-reset <CONTROLLER NAME>",
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := bdevNvmeResetController(c); err != nil {
				logrus.WithError(err).Fatalf("Failed to run reset nvme controller command")
				return err
			}
			return nil
		},
	}
}

func bdevNvmeResetController(c *cli.Command) error {
	name := c.Args().First()
	if name == "" {
		return fmt.Errorf("controller name is required")
	}

	spdkCli, err := client.NewClient(context.Background())
	if err != nil {
		return err
	}

	success, err := spdkCli.BdevNvmeResetController(name)
	if err != nil {
		return err
	}

	return util.PrintObject(success)
}

func BdevNvmeGetControllersCmd() *cli.Command {
	return &cli.Command{
		Name:  "controller-get",
		Usage: "get all nvme controllers if the name is not specified: get <CONTROLLER NAME>",
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := bdevNvmeGetControllers(c); err != nil {
				logrus.WithError(err).Fatalf("Failed to run get nvme controller command")
				return err
			}
			return nil
		},
	}
}

func bdevNvmeGetControllers(c *cli.Command) error {
	spdkCli, err := client.NewClient(context.Background())
	if err != nil {
		return err
	}

	bdevNvmeGetControllersResp, err := spdkCli.BdevNvmeGetControllers(c.Args().First())
	if err != nil {
		return err
	}

	return util.PrintObject(bdevNvmeGetControllersResp)
}

func BdevNvmeGetIoPathsCmd() *cli.Command {
	return &cli.Command{
		Name:  "io-paths-get",
		Usage: "get NVMe I/O paths of one namespace bdev, or of all bdevs when no name is given: io-paths-get [NAMESPACE BDEV NAME, e.g. Nvme0n1]",
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := bdevNvmeGetIoPaths(c); err != nil {
				logrus.WithError(err).Fatalf("Failed to run get nvme io paths command")
				return err
			}
			return nil
		},
	}
}

func bdevNvmeGetIoPaths(c *cli.Command) error {
	spdkCli, err := client.NewClient(context.Background())
	if err != nil {
		return err
	}

	bdevNvmeGetIoPathsResp, err := spdkCli.BdevNvmeGetIoPaths(c.Args().First())
	if err != nil {
		return err
	}

	return util.PrintObject(bdevNvmeGetIoPathsResp)
}

func BdevNvmeGetCmd() *cli.Command {
	return &cli.Command{
		Name: "get",
		Flags: []cli.Flag{
			&cli.Uint64Flag{
				Name:    "timeout",
				Aliases: []string{"t"},
				Usage:   "Determine the timeout of the execution",
				Value:   0,
			},
		},
		Usage: "get all Nvme bdevs if the name is not specified: \"get\", or \"get <NVME NAMESPACE NAME>\", or \"get <UUID>\"",
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := bdevNvmeGet(c); err != nil {
				logrus.WithError(err).Fatalf("Failed to run get nvme controller command")
				return err
			}
			return nil
		},
	}
}

func bdevNvmeGet(c *cli.Command) error {
	spdkCli, err := client.NewClient(context.Background())
	if err != nil {
		return err
	}

	bdevNvmeGetResp, err := spdkCli.BdevNvmeGet(c.Args().First(), c.Uint64("timeout"))
	if err != nil {
		return err
	}

	return util.PrintObject(bdevNvmeGetResp)
}

func BdevNvmeSetOptionsCmd() *cli.Command {
	return &cli.Command{
		Name:  "option-set",
		Usage: "set options for NVMe-oF controllers: option-set [options]",
		Flags: []cli.Flag{
			&cli.IntFlag{
				Name:  "ctrlr-loss-timeout-sec",
				Usage: "NVMe-oF controller loss timeout in seconds for error cases",
				Value: types.DefaultCtrlrLossTimeoutSec,
			},
			&cli.IntFlag{
				Name:  "reconnect-delay-sec",
				Usage: "NVMe-oF controller reconnect delay in seconds for error cases",
				Value: types.DefaultReconnectDelaySec,
			},
			&cli.IntFlag{
				Name:  "fast-io-fail-timeout-sec",
				Usage: "NVMe-oF controller fast I/O fail timeout in seconds for error cases",
				Value: types.DefaultFastIOFailTimeoutSec,
			},
			&cli.IntFlag{
				Name:  "transport-ack-timeout",
				Usage: "Time to wait ack until retransmission for RDMA or connection close for TCP. Range 0-31 where 0 means use default.",
				Value: types.DefaultTransportAckTimeout,
			},
			&cli.BoolFlag{
				Name:  "enable-flush",
				Usage: "Send NVMe FLUSH to controllers that report a volatile write cache instead of completing it locally",
			},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := bdevNvmeSetOptions(c); err != nil {
				logrus.WithError(err).Fatalf("Failed to run set nvme options command")
				return err
			}
			return nil
		},
	}
}

func bdevNvmeSetOptions(c *cli.Command) error {
	spdkCli, err := client.NewClient(context.Background())
	if err != nil {
		return err
	}

	result, err := spdkCli.BdevNvmeSetOptions(int32(c.Int("ctrlr-loss-timeout-sec")),
		int32(c.Int("reconnect-delay-sec")), int32(c.Int("fast-io-fail-timeout-sec")),
		int32(c.Int("transport-ack-timeout")), int32(c.Int("keep_alive_timeout_ms")),
		c.Bool("enable-flush"))
	if err != nil {
		return err
	}

	return util.PrintObject(result)
}
