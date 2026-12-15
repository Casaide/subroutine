// Toss a coin: heads or tails.
name:  "coin"
title: "Toss a coin"
steps: [{call: "rand.pick", with: in: ["heads", "tails"], as: "side"}]
