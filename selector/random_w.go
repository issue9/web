// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package selector

import (
	"math/rand/v2"
	"sync"
)

type weightedRandom struct {
	peers       []WeightedPeer
	weights     []int
	sumOfWeight int
	mux         sync.RWMutex
}

func newWeightedRandom(cap int) Updateable {
	return &weightedRandom{
		weights: make([]int, 0, cap),
		peers:   make([]WeightedPeer, 0, cap),
	}
}

func (s *weightedRandom) Next() (string, error) {
	s.mux.RLock()
	defer s.mux.RUnlock()

	l := len(s.peers)
	switch l {
	case 0:
		return "", ErrNoPeer()
	case 1:
		return s.peers[0].Addr(), nil
	default:
		weight := rand.N(s.sumOfWeight) + 1 // 排除 0
		for i, p := range s.peers {
			weight -= s.weights[i]
			if weight <= 0 {
				return p.Addr(), nil
			}
		}
		return s.peers[len(s.peers)-1].Addr(), nil
	}
}

func (s *weightedRandom) Update(peers ...Peer) {
	s.mux.Lock()
	defer s.mux.Unlock()

	s.peers = s.peers[:0]
	s.weights = s.weights[:0]
	s.sumOfWeight = 0
	for _, p := range peers {
		wp, ok := p.(WeightedPeer)
		if !ok {
			panic("p 必须实现 WeightedPeer 接口")
		}
		if wp.Weight() <= 0 {
			panic("WeightedPeer.Weight 返回值必须大于零")
		}

		s.sumOfWeight += wp.Weight()
		s.peers = append(s.peers, wp)
		s.weights = append(s.weights, wp.Weight())
	}
}
