package chores

// RotationStart returns the index of the candidate to try first: the person after
// the previous one, or after the stored index when that person has left. An empty
// pool returns -1.
func RotationStart(candidateIDs []string, lastAssignedUserID *string, lastIndex int) int {
	count := len(candidateIDs)
	if count == 0 {
		return -1
	}
	if lastAssignedUserID != nil {
		for i, userID := range candidateIDs {
			if userID == *lastAssignedUserID {
				return (i + 1) % count
			}
		}
	}
	return ((lastIndex+1)%count + count) % count
}
