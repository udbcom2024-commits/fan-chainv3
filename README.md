# FAN Chain

A lightweight, high-performance blockchain with 5-second block finality.

**Explorer**: [history.f-a-n.org](https://history.f-a-n.org)

---

## Features

- **5-Second Finality**: Every block is a checkpoint, instant confirmation
- **Single-Chain Principle**: No forks allowed, deterministic consensus
- **VRF Block Production**: Fair and unpredictable proposer selection
- **Lightweight Storage**: Historical pruning with only recent blocks retained

---

## Core Philosophy: "Five Brothers"

FAN Chain's consensus is built on a family metaphor:

| Rule | Meaning | Technical Mapping |
|------|---------|-------------------|
| **No Forks** | Single chain only | Checkpoint-based consensus |
| **Follow the Leader** | Higher checkpoint height wins | `knownHighestCheckpointHeight` |
| **Hash Decides** | Same height conflict: smaller hash wins | `peerBlockHash < myBlockHash` |
| **Cut Losses Fast** | Detect fork, immediately reorg | Instant REORG + state reset |
| **Leader Stays Strong** | True leader continues even if isolated | Single-node survival mode |

---

## Key Parameters

| Parameter | Value |
|-----------|-------|
| Total Supply | 1,400,000,000 FAN |
| Decimals | 6 (1 FAN = 1,000,000 units) |
| Block Interval | 5 seconds |
| Checkpoint Interval | 1 block |
| Minimum Stake | 1,000,000 FAN |
| Block Reward | 10 FAN |
| Transfer Fee | 1 unit |

---

## Transaction Types

| Type | Name | Fee |
|------|------|-----|
| 0 | Transfer | 1 |
| 1 | Stake | 0 |
| 2 | Unstake | 0 |
| 3 | Reward | 0 |
| 4 | Slash | 0 |

---

## Architecture

```
node/
├── api/            # REST API handlers
├── config/         # Node configuration
├── consensus/      # Validator logic
├── core/           # Block, Transaction, Account types
├── crypto/         # Signatures & encryption
├── network/        # P2P communication
├── state/          # State management & merkle tree
├── storage/        # Database & flat file storage
└── tools/          # CLI utilities (keygen, transfer, stake)
```

---

## Consensus Protocols

### Core Layer (P0-P5)

| ID | Name | Description |
|----|------|-------------|
| P0 | Fixed Supply | Total supply never changes |
| P1 | Fast Blocks | 5 seconds per block, 1 checkpoint per block |
| P2 | VRF + Hash Tiebreaker | VRF selects proposer; hash comparison resolves conflicts |
| P3 | Asset Finality | Account balances are always deterministic |
| P4 | History Pruning | Validators keep only recent blocks; full history on archive node |
| P5 | Fault Tolerance | 5-second leader timeout triggers failover |

### Fork Resolution

When two validators produce blocks at the same height:

1. Compare block hashes as strings (lexicographic order)
2. Smaller hash wins ("big brother")
3. Losing node immediately rolls back and follows winner

```
hash1: 3b8576f3... (smaller = wins)
hash2: 5b18e6fe... (larger = loses)
```

This ensures:
- Deterministic outcome (all nodes agree)
- No timestamp manipulation possible
- Fair (hash is unpredictable)

---

## Building

```bash
# On Linux
go build -o fan-chain

# Cross-compile for Linux from Windows
GOOS=linux GOARCH=amd64 go build -o fan-chain
```

---

## Running a Node

```bash
./fan-chain
```

Default ports:
- API: 9000
- P2P: 9001

---

## API Endpoints

| Endpoint | Description |
|----------|-------------|
| `GET /api/block/:height` | Get block by height |
| `GET /api/account/:address` | Get account balance |
| `GET /api/transaction/:hash` | Get transaction details |
| `POST /api/transaction` | Submit transaction |

---

## License

MIT

---

## Links

- Explorer: [history.f-a-n.org](https://history.f-a-n.org)
