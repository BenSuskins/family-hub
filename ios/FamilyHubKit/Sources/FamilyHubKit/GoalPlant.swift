import Foundation

/// The kind of plant that stands for a goal. A goal keeps the same one everywhere.
public enum GoalPlantVariety: String, CaseIterable, Sendable {
    case daisy, tulip, sunflower, bluebell, lupin

    /// Uses a fixed hash, because Swift's `hashValue` changes each time the app starts.
    public init(goalID: String) {
        let hash = goalID.utf8.reduce(UInt64(0xcbf2_9ce4_8422_2325)) { ($0 ^ UInt64($1)) &* 0x100_0000_01b3 }
        self = Self.allCases[Int(hash % UInt64(Self.allCases.count))]
    }

    /// The chosen flower, or one picked from the goal's ID.
    public init(flower: String?, goalID: String) {
        self = flower.flatMap { GoalPlantVariety(rawValue: $0) } ?? GoalPlantVariety(goalID: goalID)
    }

    /// One flower for each win, up to `limit`. Takes one from each goal in turn, so a long-running goal does not crowd out the rest.
    public static func bunch(_ wins: [(variety: GoalPlantVariety, count: Int)], limit: Int) -> [GoalPlantVariety] {
        var flowers: [GoalPlantVariety] = []
        var round = 0
        while flowers.count < limit {
            let next = wins.filter { $0.count > round }.map { $0.variety }
            if next.isEmpty { break }
            flowers += next
            round += 1
        }
        return Array(flowers.prefix(limit))
    }
}

extension Goal {
    /// The chosen flower, or one picked from the goal's ID.
    public var variety: GoalPlantVariety { GoalPlantVariety(flower: flower, goalID: id) }
}

/// How far a goal's plant has grown. It never wilts, so being behind pace looks the same as being on track.
public enum GoalPlantStage: Int, CaseIterable, Comparable, Sendable {
    case seed, sprout, leafy, bud, bloom

    /// Only a completed goal blooms, however close the fraction is to 1.
    public init(fraction: Double, isComplete: Bool) {
        if isComplete {
            self = .bloom
        } else if fraction >= 2.0 / 3 {
            self = .bud
        } else if fraction >= 1.0 / 3 {
            self = .leafy
        } else if fraction > 0 {
            self = .sprout
        } else {
            self = .seed
        }
    }

    public static func < (left: Self, right: Self) -> Bool { left.rawValue < right.rawValue }
}
