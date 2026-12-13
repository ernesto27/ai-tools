# EC2 pricing for Software Factory

For one workflow at a time, start with an `m7i.large` running Ubuntu Server x86_64, with 2 vCPUs, 8 GiB of RAM, and a 50 GiB `gp3` EBS volume. This costs **$77.58 per month in Northern Virginia** or **$124.87 per month in São Paulo** when running 24/7. See the [Ubuntu server setup](README.md) for installation.

| Instance | vCPUs | RAM | `gp3` disk | N. Virginia per hour | N. Virginia per month | São Paulo per hour | São Paulo per month |
|---|---:|---:|---:|---:|---:|---:|---:|
| `t3.medium` | 2 | 4 GiB | 40 GiB | $0.0416 | $33.57 | $0.0672 | $55.14 |
| `m7i.large` | 2 | 8 GiB | 50 GiB | $0.1008 | $77.58 | $0.16065 | $124.87 |
| `m7i.xlarge` | 4 | 16 GiB | 100 GiB | $0.2016 | $155.17 | $0.3213 | $249.75 |

Rates checked December 3, 2026, in USD for Linux On-Demand. Hourly rates cover compute. Monthly estimates include 730 compute hours and the listed disk at standard `gp3` performance. Taxes, public IPv4, data transfer, and any Codex or Claude charges are separate. [AWS Northern Virginia price list](https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonEC2/current/us-east-1/index.json) · [AWS São Paulo price list](https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonEC2/current/sa-east-1/index.json)

At **100 compute hours per month**, the `m7i.large` with its 50 GiB disk costs **$14.08 in Northern Virginia** or **$23.67 in São Paulo**. Stopping the instance between runs pauses compute billing. The disk continues to incur charges for as long as it is provisioned. [AWS stop and start billing](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/how-ec2-instance-stop-start-works.html)
