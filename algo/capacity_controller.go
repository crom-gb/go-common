package algo

import (
	"sync/atomic"
	"time"
)

// CacheStats provides context for growth/shrink decisions.
type CacheStats struct {
	Capacity int
	Size     int
	HitRate  float64
	MissRate float64

	AllocBytes uint64  // runtime.MemStats.Alloc
	SysBytes   uint64  // runtime.MemStats.Sys
	UsedRatio  float64 // Alloc/Sys

	// For tracking thrashing prevention
	LastResizeSize int

	// Throughput tracking
	RequestCount   uint64  // Total requests processed
	PeakThroughput uint64  // Peak throughput observed
	RequestsPerMin float64 // Smoothed requests per minute (EMA-based)
}

// CapacityController defines the interface for adaptive cache resizing strategies.
type CapacityController interface {
	RecordRequest()
	// ShouldGrow returns true if the cache should increase its capacity.
	// The parameters give context like current usage and memory stats.
	ShouldGrow(stats CacheStats) bool

	// ShouldShrink returns true if the cache should decrease its capacity.
	ShouldShrink(stats CacheStats) bool

	// NextCapacity computes the next capacity value based on the current one.
	NextCapacity(current int, grow bool) int
}

// DefaultCapacityController implements the original DynamicLFU auto-resize strategy
// - Grows by 2x when size/capacity >= loadFactor
// - Shrinks when memory usage exceeds memThreshold
type DefaultCapacityController struct {
	LoadFactor   float64 // Trigger growth when size/capacity >= loadFactor (default 0.9)
	GrowFactor   float64 // Growth multiplier (default 2.0 for 2x growth)
	ShrinkFactor float64 // Shrink to this ratio when memory pressure (default 0.5)
	MemThreshold float64 // Memory usage threshold to trigger shrink (default 0.85)
}

// RecordRequest is a no-op for DefaultCapacityController as it doesn't track requests
func (d *DefaultCapacityController) RecordRequest() {
	// No-op: DefaultCapacityController only uses memory-based metrics
}

// NewDefaultCapacityController creates a controller with the original DynamicLFU defaults
func NewDefaultCapacityController() *DefaultCapacityController {
	return &DefaultCapacityController{
		LoadFactor:   0.9,
		GrowFactor:   2.0,
		ShrinkFactor: 0.5,
		MemThreshold: 0.85,
	}
}

func NewCapacityController(
	loadFactor float64,
	growFactor float64,
	shrinkFactor float64,
	memThreshold float64,
) CapacityController {
	return &DefaultCapacityController{
		LoadFactor:   loadFactor,
		GrowFactor:   growFactor,
		ShrinkFactor: shrinkFactor,
		MemThreshold: memThreshold,
	}
}

func (d *DefaultCapacityController) ShouldGrow(stats CacheStats) bool {
	// Grow when size/capacity >= loadFactor
	if stats.Capacity == 0 {
		return false
	}
	loadRatio := float64(stats.Size) / float64(stats.Capacity)
	return loadRatio >= d.LoadFactor
}

func (d *DefaultCapacityController) ShouldShrink(stats CacheStats) bool {
	// Shrink when memory usage exceeds threshold
	if stats.UsedRatio <= d.MemThreshold {
		return false
	}

	// Prevent thrashing: only shrink if size has decreased significantly since last resize
	if stats.LastResizeSize > 0 && stats.Size >= int(float64(stats.LastResizeSize)*0.8) {
		return false
	}

	// Calculate potential new capacity
	newCapacity := int(float64(stats.Size) / d.ShrinkFactor)

	// Only shrink if it's a significant reduction (at least 25%)
	return newCapacity < int(float64(stats.Capacity)*0.75)
}

func (d *DefaultCapacityController) NextCapacity(current int, grow bool) int {
	if grow {
		return int(float64(current) * d.GrowFactor)
	}
	// When shrinking, base it on the shrink factor
	return int(float64(current) * d.ShrinkFactor)
}

// MemoryBasedController implements a memory-pressure based resizing strategy
type MemoryBasedController struct {
	TargetRatio  float64 // e.g. 0.7 means grow if under 70% usage
	GrowFactor   float64 // e.g. 1.2 = +20%
	ShrinkFactor float64 // e.g. 0.8 = -20%
}

// RecordRequest is a no-op for MemoryBasedController
func (m *MemoryBasedController) RecordRequest() {
	// No-op: MemoryBasedController only uses memory-based metrics
}

func (m *MemoryBasedController) ShouldGrow(stats CacheStats) bool {
	return stats.UsedRatio < m.TargetRatio*0.5
}

func (m *MemoryBasedController) ShouldShrink(stats CacheStats) bool {
	return stats.UsedRatio > m.TargetRatio
}

func (m *MemoryBasedController) NextCapacity(current int, grow bool) int {
	if grow {
		return int(float64(current) * m.GrowFactor)
	}
	return int(float64(current) * m.ShrinkFactor)
}

// LoadBasedController implements a simple load-based resizing strategy
// Ignores memory pressure, only considers cache load
type LoadBasedController struct {
	HighWaterMark float64 // Grow when size/capacity >= this (e.g., 0.9)
	LowWaterMark  float64 // Shrink when size/capacity <= this (e.g., 0.3)
	GrowFactor    float64 // Growth multiplier (e.g., 2.0)
	ShrinkFactor  float64 // Shrink multiplier (e.g., 0.5)
}

// RecordRequest is a no-op for LoadBasedController
func (l *LoadBasedController) RecordRequest() {
	// No-op: LoadBasedController only uses cache size metrics
}

func (l *LoadBasedController) ShouldGrow(stats CacheStats) bool {
	if stats.Capacity == 0 {
		return false
	}
	loadRatio := float64(stats.Size) / float64(stats.Capacity)
	return loadRatio >= l.HighWaterMark
}

func (l *LoadBasedController) ShouldShrink(stats CacheStats) bool {
	if stats.Capacity == 0 {
		return false
	}
	loadRatio := float64(stats.Size) / float64(stats.Capacity)
	return loadRatio <= l.LowWaterMark
}

func (l *LoadBasedController) NextCapacity(current int, grow bool) int {
	if grow {
		return int(float64(current) * l.GrowFactor)
	}
	return int(float64(current) * l.ShrinkFactor)
}

// ThroughputBasedController implements a throughput-aware resizing strategy
// Shrinks capacity when:
// - Request rate (RPM × ThroughputMultiplier) is significantly lower than capacity
// This works seamlessly with the standard CapacityController interface
type ThroughputBasedController struct {
	LoadFactor           float64 // Trigger growth when size/capacity >= loadFactor (default 0.9)
	GrowFactor           float64 // Growth multiplier (default 2.0)
	ShrinkFactor         float64 // Shrink multiplier (default 0.7)
	ThroughputMultiplier float64 // RPM to capacity ratio for grow/shrink decisions (default 0.3)
	MinCapacity          int     // Don't shrink below this (default 10)
	SampleInterval       uint64  // Update RPM every N requests (default 1000)

	// Internal metrics tracking (not exposed in constructor)
	requestCount   uint64  // Total requests recorded
	lastSampleTime int64   // Last sample timestamp (Unix nano)
	lastCount      uint64  // Request count at last sample
	currentRPM     float64 // Current requests per minute (EMA)
	smoothingAlpha float64 // EMA smoothing factor (default 0.15)

	// Anti-thrashing protection
	lastResize          time.Time
	lastResizeTime      int64         // Last resize timestamp (Unix nano)
	lastResizeDirection int           // 1 for grow, -1 for shrink, 0 for none
	cooldownPeriod      time.Duration // Minimum time between opposite resize actions (nanoseconds)
}

// NewThroughputBasedController creates a throughput-aware controller with sensible defaults
func NewThroughputBasedController() *ThroughputBasedController {
	return &ThroughputBasedController{
		LoadFactor:           0.9,             // Grow at 90% full
		GrowFactor:           2.0,             // Double on grow
		ShrinkFactor:         0.4,             // Shrink to 40% of current
		ThroughputMultiplier: 0.3,             // RPM × 0.3 compared to capacity for decisions
		MinCapacity:          10,              // Don't go below 10
		SampleInterval:       1000,            // Update RPM every 1000 requests
		requestCount:         0,               // Initialize counter
		lastSampleTime:       0,               // No samples yet
		lastCount:            0,               // No samples yet
		currentRPM:           0,               // No rate calculated yet
		smoothingAlpha:       0.15,            // Default EMA smoothing factor
		lastResizeTime:       0,               // No resize yet
		lastResizeDirection:  0,               // No resize yet
		cooldownPeriod:       time.Second * 5, // 2 minute cooldown between opposite actions
	}
}

// RecordRequest records a cache request for throughput tracking
// This method is called by the cache on every Get/Set operation
// It uses EMA (Exponential Moving Average) to calculate smoothed requests per minute
func (t *ThroughputBasedController) RecordRequest() {
	// Atomically increment request count
	count := atomic.AddUint64(&t.requestCount, 1)

	// Sample and update RPM every SampleInterval requests to reduce overhead
	if count%t.SampleInterval == 0 {
		t.updateRPM()
	}
}

// updateRPM updates the requests per minute using EMA
func (t *ThroughputBasedController) updateRPM() {
	now := time.Now().UnixNano()
	currentCount := atomic.LoadUint64(&t.requestCount)

	// First sample - just record baseline
	if t.lastSampleTime == 0 {
		t.lastCount = currentCount
		t.lastSampleTime = now
		t.currentRPM = 0
		return
	}

	// Calculate time elapsed in minutes
	elapsedNanos := now - t.lastSampleTime
	elapsedMinutes := float64(elapsedNanos) / float64(time.Minute)

	// Avoid division by zero for very fast consecutive calls
	if elapsedMinutes < 0.001 { // Less than 60ms
		return
	}

	// Calculate instantaneous rate (requests in this period / minutes elapsed)
	requestsDelta := float64(currentCount - t.lastCount)
	instantaneousRPM := requestsDelta / elapsedMinutes

	// Apply EMA smoothing: newValue = alpha * current + (1 - alpha) * previous
	alpha := t.smoothingAlpha
	t.currentRPM = alpha*instantaneousRPM + (1-alpha)*t.currentRPM

	// Update last sample values
	t.lastCount = currentCount
	t.lastSampleTime = now
}

// GetRequestsPerMinute returns the current smoothed requests per minute
func (t *ThroughputBasedController) GetRequestsPerMinute() float64 {
	return t.currentRPM
}

func (t *ThroughputBasedController) ShouldGrow(stats CacheStats) bool {
	// Grow when size/capacity >= loadFactor
	if stats.Capacity == 0 {
		return false
	}

	if t.currentRPM == 0 {
		// No data yet, be conservative
		return false
	}

	timeSinceResize := time.Since(t.lastResize)
	if timeSinceResize < t.cooldownPeriod {
		return false // Still in cooldown period
	}
	// Anti-thrashing: Don't grow immediately after shrinking
	// if t.lastResizeDirection == -1 { // Last action was shrink
	// 	now := time.Now().UnixNano()
	// 	timeSinceResize := now - t.lastResizeTime
	// 	if timeSinceResize < t.cooldownPeriod {
	// 		return false // Still in cooldown period
	// 	}
	// }

	isHighRPM := t.currentRPM*t.ThroughputMultiplier >= float64(stats.Capacity)
	loadRatio := float64(stats.Size) / float64(stats.Capacity)
	return loadRatio >= t.LoadFactor && isHighRPM
}

func (t *ThroughputBasedController) ShouldShrink(stats CacheStats) bool {
	// Don't shrink if below minimum capacity
	if stats.Capacity <= t.MinCapacity {
		return false
	}

	// No throughput data yet
	if t.currentRPM == 0 {
		return false
	}

	timeSinceResize := time.Since(t.lastResize)
	if timeSinceResize < t.cooldownPeriod {
		return false // Still in cooldown period
	}

	// Anti-thrashing: Don't shrink immediately after growing
	// if t.lastResizeDirection == 1 { // Last action was grow
	// 	now := time.Now().UnixNano()
	// 	timeSinceResize := now - t.lastResizeTime
	// 	if timeSinceResize < t.cooldownPeriod {
	// 		return false // Still in cooldown period
	// 	}
	// }

	// If RPM × ThroughputMultiplier >= capacity, throughput is healthy, no need to shrink
	if t.currentRPM*t.ThroughputMultiplier >= float64(stats.Capacity) {
		return false
	}

	// Additional check: Only shrink if capacity is significantly over-provisioned
	// Use hysteresis: shrink threshold should be lower than grow threshold
	// If we grew at LoadFactor 0.9, we should shrink when load drops below 0.5
	// loadRatio := float64(stats.Size) / float64(stats.Capacity)
	// shrinkThreshold := t.LoadFactor * 0.5 // Hysteresis: 0.9 * 0.5 = 0.45

	// if loadRatio > shrinkThreshold {
	// 	return false // Load is still relatively high, don't shrink yet
	// }

	// Both conditions met: low capacity utilization and low throughput
	return true
}

func (t *ThroughputBasedController) NextCapacity(current int, grow bool) int {
	// Record resize action for anti-thrashing
	t.lastResizeTime = time.Now().UnixNano()
	t.lastResize = time.Now()

	if grow {
		t.lastResizeDirection = 1 // Growing
		return int(float64(current) * t.GrowFactor)
	}

	// Shrinking
	t.lastResizeDirection = -1

	// When shrinking, reduce to ShrinkFactor of current capacity
	// This provides a buffer above actual usage
	newCapacity := int(float64(current) * t.ShrinkFactor)

	// Ensure we don't go below minimum
	if newCapacity < t.MinCapacity {
		newCapacity = t.MinCapacity
	}

	return newCapacity
}
