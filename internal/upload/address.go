package upload

import (
	"context"
	"crypto/rand"
	"errors"
	"net/netip"

	"github.com/retouching/dxd.moe/internal/database"
)

// ErrBlockNotFound is returned when an IP block does not exist.
var ErrBlockNotFound = errors.New("ip block not found")

// ParseRange reads an IP address or a range such as 192.0.2.0/24.
func ParseRange(text string) (netip.Prefix, bool) {
	if address, err := netip.ParseAddr(text); err == nil && address.Zone() == "" {
		address = address.Unmap()
		return netip.PrefixFrom(address, address.BitLen()), true
	}
	prefix, err := netip.ParsePrefix(text)
	if err != nil || prefix.Addr().Is4In6() {
		return netip.Prefix{}, false
	}
	return prefix.Masked(), true
}

func (s *Service) checkAddress(ctx context.Context, sender Sender) error {
	if sender.Account != nil {
		return nil
	}
	block, err := s.db.ActiveIPBlock(ctx, rangesOf(sender.Address), s.now().Unix())
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return &BlockedError{Until: block.Until}
}

// rangesOf returns every range that contains an address, as ParseRange writes them.
func rangesOf(address netip.Addr) []string {
	address = address.Unmap().WithZone("")
	ranges := make([]string, 0, address.BitLen()+1)
	for bits := range address.BitLen() + 1 {
		ranges = append(ranges, netip.PrefixFrom(address, bits).Masked().String())
	}
	return ranges
}

// AddressBlocks returns a page of the active IP blocks and their number.
func (s *Service) AddressBlocks(ctx context.Context, page database.Page) ([]database.IPBlock, int64, error) {
	return s.db.IPBlocks(ctx, page, s.now().Unix())
}

// BlockAddress stops the anonymous uploads of a range until this Unix time, or forever with 0. It also cancels those in progress.
func (s *Service) BlockAddress(ctx context.Context, prefix netip.Prefix, until int64) (*database.IPBlock, error) {
	ctx = context.WithoutCancel(ctx)
	block, err := s.db.SaveIPBlock(ctx, &database.IPBlock{ID: rand.Text(), Range: prefix.String(), Until: until, CreatedAt: s.now().Unix()})
	if err != nil {
		return nil, err
	}
	uploads, err := s.db.AnonymousUploads(ctx)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for i := range uploads {
		if uploads[i].IP == nil {
			continue
		}
		if address, err := netip.ParseAddr(*uploads[i].IP); err == nil && prefix.Contains(address.Unmap().WithZone("")) {
			ids = append(ids, uploads[i].ID)
		}
	}
	return block, s.cancelAll(ctx, ids)
}

// UnblockAddress ends an IP block.
func (s *Service) UnblockAddress(ctx context.Context, id string) error {
	err := s.db.DeleteIPBlock(ctx, id)
	if errors.Is(err, database.ErrNotFound) {
		return ErrBlockNotFound
	}
	return err
}
