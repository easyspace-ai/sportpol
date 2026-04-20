package risk

// TrailingStopTriggered implements doc 6.2: bid <= highWater * (1 - trailPct).
func TrailingStopTriggered(highWater, bid, trailPct float64) bool {
	if highWater <= 0 || bid <= 0 || trailPct <= 0 || trailPct >= 1 {
		return false
	}
	return bid <= highWater*(1-trailPct)
}

// GlobalTakeProfitTriggered implements doc 6.3 on bid mark values.
func GlobalTakeProfitTriggered(totalCost, totalBidValue, takeProfitPct float64) bool {
	if totalCost <= 0 || takeProfitPct <= 0 {
		return false
	}
	return (totalBidValue - totalCost) >= totalCost*takeProfitPct
}
