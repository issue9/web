// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package registry

import (
	"testing"

	"github.com/issue9/assert/v6"

	"github.com/issue9/web/selector"
)

func TestMarshalPeers(t *testing.T) {
	a := assert.New(t, false)

	peers := []selector.Peer{
		selector.NewPeer("http://localhost:8080"),
		selector.NewPeer("http://localhost:8081"),
		selector.NewPeer("http://localhost:8082"),
	}

	buf, err := marshalPeers(peers)
	a.NotError(err).NotNil(buf)
	defer buf.Free()

	got, err := unmarshalPeers(func() selector.Peer { return selector.NewPeer("") }, buf.Bytes())
	a.NotError(err).Length(got, len(peers))
	if len(got) != len(peers) {
		return
	}
	for i := range got {
		a.Equal(got[i].Addr(), peers[i].Addr())
	}

	// 带权重的节点同样不能出现重复或权重丢失
	wpeers := []selector.Peer{
		selector.NewWeightedPeer("http://localhost:8080", 1),
		selector.NewWeightedPeer("http://localhost:8081", 3),
		selector.NewWeightedPeer("http://localhost:8082", 5),
	}
	buf, err = marshalPeers(wpeers)
	a.NotError(err).NotNil(buf)
	defer buf.Free()

	wgot, err := unmarshalPeers(func() selector.Peer { return selector.NewWeightedPeer("", 0) }, buf.Bytes())
	a.NotError(err).Length(wgot, len(wpeers))
	if len(wgot) != len(wpeers) {
		return
	}
	for i := range wgot {
		a.Equal(wgot[i].Addr(), wpeers[i].Addr())
		a.Equal(wgot[i].(selector.WeightedPeer).Weight(), wpeers[i].(selector.WeightedPeer).Weight())
	}
}
