package algo

// // Collect items to keep
// type itemToKeep[K comparable, V any] struct {
// 	key   K
// 	value V
// 	freq  int
// }

// type DynamicLFUV4[K comparable, V any] struct {
// 	cache       *LFUCacheV2[K, V]
// 	minCapacity int // Minimum capacity (won't shrink below this)
// 	maxCapacity int // Maximum capacity (won't grow beyond this)
// 	controller  CapacityController
// }

// func NewDynamicLFUV4[K comparable, V any](initialCapacity int) TypedCache[K, V] {
// 	return &DynamicLFUV4[K, V]{
// 		cache:       NewLFUV2[K, V](initialCapacity).(*LFUCacheV2[K, V]),
// 		minCapacity: 10,
// 		maxCapacity: initialCapacity * 1000,
// 		controller:  NewThroughputBasedController(),
// 	}
// }

// func (d *DynamicLFUV4[K, V]) Get(key K) (V, bool) {
// 	d.controller.RecordRequest()
// 	defer d.autoResize()
// 	return d.cache.Get(key)
// }

// func (d *DynamicLFUV4[K, V]) Set(key K, value V) bool {
// 	d.controller.RecordRequest()
// 	defer d.autoResize()
// 	return d.cache.Set(key, value)
// }

// func (d *DynamicLFUV4[K, V]) Delete(key K) bool {
// 	return d.cache.Delete(key)
// }

// func (d *DynamicLFUV4[K, V]) Len() int {
// 	return d.cache.Len()
// }

// func (d *DynamicLFUV4[K, V]) autoResize() {
// 	if d.controller.ShouldShrink(CacheStats{
// 		Capacity: d.cache.capacity,
// 	}) {
// 		newCapacity := d.controller.NextCapacity(d.cache.capacity, false)
// 		if newCapacity < d.minCapacity {
// 			newCapacity = d.minCapacity
// 		}

// 		// Only shrink if it's a meaningful reduction
// 		if newCapacity < d.cache.capacity {
// 			// log.Printf("DynamicLFUV4: Shrinking cache from %d to %d", d.cache.capacity, newCapacity)
// 			d.Resize(newCapacity)
// 		}

// 		return
// 	}

// 	if d.controller.ShouldGrow(CacheStats{
// 		Capacity: d.cache.capacity,
// 		Size:     d.Len(),
// 	}) {
// 		newCapacity := d.controller.NextCapacity(d.cache.capacity, true)
// 		if newCapacity > d.maxCapacity {
// 			newCapacity = d.maxCapacity
// 		}

// 		// Only grow if it's a meaningful increase
// 		if newCapacity > d.cache.capacity {
// 			// log.Printf("DynamicLFUV4: Growing cache from %d to %d", d.cache.capacity, newCapacity)
// 			d.Resize(newCapacity)
// 		}
// 	}
// }

// func (d *DynamicLFUV4[K, V]) Resize(newCapacity int) bool {
// 	oldCapacity := d.cache.capacity
// 	isGrow := newCapacity > oldCapacity

// 	// Enforce capacity bounds
// 	if newCapacity > d.maxCapacity {
// 		newCapacity = d.maxCapacity
// 	}
// 	if newCapacity < d.minCapacity {
// 		newCapacity = d.minCapacity
// 	}

// 	// No change needed
// 	if newCapacity == oldCapacity {
// 		return true
// 	}

// 	if isGrow {
// 		// Growth: Just update capacity in-place (O(1) operation)
// 		d.cache.mu.Lock()
// 		d.cache.capacity = newCapacity
// 		d.cache.mu.Unlock()
// 		log.Printf("DynamicLFUV4: Grew cache capacity %d → %d (in-place)", oldCapacity, newCapacity)
// 		return true
// 	}

// 	// Shrink: Create new cache and copy top K items
// 	return d.shrink(newCapacity)
// }

// func (d *DynamicLFUV4[K, V]) shrink(newCapacity int) bool {
// 	d.cache.mu.Lock()
// 	currentSize := len(d.cache.items)
// 	// oldCapacity := d.cache.capacity
// 	d.cache.mu.Unlock()

// 	if currentSize <= newCapacity {
// 		d.cache.mu.Lock()
// 		d.cache.capacity = newCapacity
// 		d.cache.mu.Unlock()
// 		return true
// 	}

// 	// log.Printf("DynamicLFUV4: Shrinking cache %d → %d by creating new cache (keeping %d items)",
// 	// oldCapacity, newCapacity, newCapacity)

// 	// Create new LFU cache with target capacity
// 	newCache := NewLFUV2[K, V](newCapacity).(*LFUCacheV2[K, V])

// 	items := make([]itemToKeep[K, V], 0, newCapacity)

// 	d.cache.mu.RLock()
// 	// Iterate freqList from Back (High Freq) to Front (Low Freq)
// 	for e := d.cache.freqList.Back(); e != nil && len(items) < newCapacity; e = e.Prev() {
// 		freqNode := e.Value.(*freqNodeV2[K, V])
// 		// Iterate items from Front (MRU) to Back (LRU)
// 		for ie := freqNode.items.Front(); ie != nil && len(items) < newCapacity; ie = ie.Next() {
// 			lfuItem := ie.Value.(*lfuItemV2[K, V])
// 			items = append(items, itemToKeep[K, V]{
// 				key:   lfuItem.key,
// 				value: lfuItem.value,
// 				freq:  freqNode.freq,
// 			})
// 		}
// 	}
// 	d.cache.mu.RUnlock()

// 	// Populate new cache
// 	for _, item := range items {
// 		newCache.Set(item.key, item.value)
// 		// Restore frequency
// 		if item.freq > 1 {
// 			newCache.mu.Lock()
// 			if entry, exists := newCache.items[item.key]; exists {
// 				for f := 1; f < item.freq; f++ {
// 					newCache.incrementFreq(entry)
// 				}
// 			}
// 			newCache.mu.Unlock()
// 		}
// 	}

// 	// Replace old cache
// 	d.cache = newCache

// 	// log.Printf("DynamicLFUV4: Successfully shrunk cache, new size: %d", d.cache.Len())
// 	return true
// }
