// Roll a die: a number from 1 to 6.
name:  "dice"
title: "Roll a die"
steps: [{call: "rand.int", with: {from: 1, to: 6}, as: "roll"}]
