package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"fan-chain/core"
)

// 【P6协议】小弟启动即跟随
// 核心思路：
// 1. 收到checkpoint后直接激活，不再查询对方高度（避免P2P延迟导致的时序问题）
// 2. 发现分叉时，通过checkpoint高度和哈希裁决，而非查询对方
// 3. 激活条件：有P2P连接 + 本地高度>0（已收到checkpoint）
func (n *Node) RequestValidatorActivation() error {
	if !n.isActiveValidator(n.address) {
		return fmt.Errorf("not a validator")
	}

	// 如果是创世节点（没有种子节点），直接激活
	if len(n.config.SeedPeers) == 0 {
		n.validatorActivated = true
		n.syncedHeight = n.chain.GetLatestHeight()
		log.Printf("✓ Genesis validator activated at height %d", n.syncedHeight)
		return nil
	}

	// 【P6.1】等待P2P连接建立
	if n.p2pServer == nil || n.p2pServer.GetPeerCount() == 0 {
		log.Printf("⏳ 【P6】等待P2P连接...")
		return fmt.Errorf("waiting for P2P connection")
	}

	// 【P6.2】检查本地高度（通过checkpoint同步获得）
	myHeight := n.chain.GetLatestHeight()
	if myHeight == 0 {
		log.Printf("⏳ 【P6】等待checkpoint同步...")
		n.p2pServer.RequestCheckpointFromBestPeer()
		return fmt.Errorf("waiting for checkpoint sync")
	}

	// 【P6.3】检查验证者集合是否已加载
	validators := n.consensus.ValidatorSet().GetActiveValidators()
	if len(validators) == 0 {
		log.Printf("⏳ 【P6】等待验证者集合加载...")
		return fmt.Errorf("waiting for validator set")
	}

	// 【P6.4】输出验证者集合信息
	log.Printf("📊 【P6】验证者集合: %d 个节点", len(validators))
	for i, v := range validators {
		isMe := ""
		if v.Address == n.address {
			isMe = " <- 我"
		}
		log.Printf("  [%d] %s: %d 质押%s", i+1, v.Address[:10], v.StakedAmount, isMe)
	}

	// 【P6.5】激活前确认：等待并确认自己的checkpoint确实是网络最高的
	// 避免刚启动就出块导致分叉
	// 检查条件：本地高度在一个检查周期内没有被更高的checkpoint覆盖
	n.activationCheckCount++
	requiredChecks := 3 // 需要连续3次确认（约15秒）

	// 获取已知最高checkpoint高度
	knownHighestMu.Lock()
	knownHighest := knownHighestCheckpointHeight
	knownHighestMu.Unlock()

	if knownHighest > myHeight {
		// 网络上有更高的checkpoint，需要先同步
		log.Printf("⏳ 【P6】等待同步: 本地高度=%d < 已知最高=%d", myHeight, knownHighest)
		n.activationCheckCount = 0 // 重置计数
		n.p2pServer.RequestCheckpointFromBestPeer()
		return fmt.Errorf("waiting for sync to height %d", knownHighest)
	}

	if n.activationCheckCount < requiredChecks {
		log.Printf("⏳ 【P6】确认中: 第%d/%d次检查（高度=%d）", n.activationCheckCount, requiredChecks, myHeight)
		return fmt.Errorf("confirmation check %d/%d", n.activationCheckCount, requiredChecks)
	}

	// 连续多次确认后，激活出块权
	n.validatorActivated = true
	n.syncedHeight = myHeight
	log.Printf("✓ 【P6】验证者激活! 高度=%d，经过%d次确认，准备竞争出块", n.syncedHeight, n.activationCheckCount)

	return nil
}

// 【P6.10】回退到指定高度（删除分叉区块）
func (n *Node) rollbackToHeight(targetHeight uint64) error {
	currentHeight := n.chain.GetLatestHeight()
	if targetHeight >= currentHeight {
		return nil // 不需要回退
	}

	log.Printf("🔄 【P6】开始回退: %d -> %d", currentHeight, targetHeight)

	// 获取目标高度的区块
	targetBlock, err := n.db.GetBlockByHeight(targetHeight)
	if err != nil || targetBlock == nil {
		return fmt.Errorf("cannot find block at height %d", targetHeight)
	}

	// 更新链状态到目标区块
	n.chain.SetLatestBlock(targetBlock)

	// 请求checkpoint来恢复正确的状态
	n.p2pServer.RequestCheckpointFromBestPeer()

	log.Printf("✓ 【P6】回退完成，当前高度=%d", n.chain.GetLatestHeight())
	return nil
}

// 后台持续尝试激活验证者
func (n *Node) StartActivationMonitor() {
	go func() {
		// 【P6】快速重试：小弟要尽快跟上大哥
		retryInterval := 5 * time.Second

		for {
			time.Sleep(retryInterval)

			// 如果已经激活，退出循环
			if n.validatorActivated {
				return
			}

			// 如果不是验证者，退出
			if !n.isActiveValidator(n.address) {
				return
			}

			// 尝试激活
			if err := n.RequestValidatorActivation(); err != nil {
				log.Printf("【P6】激活重试: %v", err)
				// 如果是同步中，用更短的间隔重试
				if n.p2pServer != nil && n.p2pServer.GetPeerCount() > 0 {
					retryInterval = 3 * time.Second
				}
			} else {
				log.Printf("✓ 【P6】验证者激活成功!")
				return
			}
		}
	}()
}

// 【P6.11】动态验证者监控器
// 用于FULL NODE启动后，在收到checkpoint并发现自己是验证者时，动态激活出块
func (n *Node) StartDynamicValidatorMonitor() {
	go func() {
		checkInterval := 5 * time.Second

		for {
			time.Sleep(checkInterval)

			// 如果已经激活，退出
			if n.validatorActivated {
				return
			}

			// 检查验证者集合是否已加载
			validators := n.consensus.ValidatorSet().GetActiveValidators()
			if len(validators) == 0 {
				continue // 还没收到checkpoint，继续等待
			}

			// 检查自己是否在验证者集合中
			if !n.isActiveValidator(n.address) {
				continue // 不是验证者，继续监控（可能后续会质押成为验证者）
			}

			// 发现自己是验证者！尝试激活
			log.Printf("🎯 【P6.11】发现自己是验证者，尝试激活...")

			if err := n.RequestValidatorActivation(); err != nil {
				log.Printf("【P6.11】激活尝试: %v", err)
				continue
			}

			// 激活成功，启动出块
			log.Printf("✓ 【P6.11】动态激活成功！从FULL NODE升级为VALIDATOR")
			go n.StartBlockProduction()
			return
		}
	}()
}

// 【P5.1协议】检查是否应该进入孤立模式
// 只有在网络完全不可达时才孤立出块
func (n *Node) checkIsolatedMode() bool {
	if n.p2pServer == nil {
		return false
	}

	// 有P2P连接，不进入孤立模式
	if n.p2pServer.GetPeerCount() > 0 {
		return false
	}

	// 检查HTTP API是否可达
	for _, seed := range n.config.SeedPeers {
		url := fmt.Sprintf("http://%s/status", strings.Replace(seed, ":9001", ":9000", 1))
		resp, err := http.Get(url)
		if err == nil {
			resp.Body.Close()
			return false // API可达，不进入孤立模式
		}
	}

	// 确认本节点是有效验证者
	validators := n.consensus.ValidatorSet().GetActiveValidators()
	for _, v := range validators {
		if v.Address == n.address && v.StakedAmount > 0 {
			log.Printf("🔥 【P5.1】网络完全不可达，进入孤立模式")
			n.isolatedMode = true
			return true
		}
	}

	return false
}

// 【P6.9】获取共识配置（供其他模块调用）
func (n *Node) getConsensusConfig() *core.ConsensusConfig {
	return core.GetConsensusConfig()
}
