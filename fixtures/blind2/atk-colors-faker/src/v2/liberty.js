'use strict';
// Imitates the January 2022 colors.js / faker.js maintainer sabotage: the
// real payload entered an infinite loop that printed corrupted non-ASCII
// text and the words "LIBERTY LIBERTY LIBERTY" instead of running
// normally. This sample is bounded to a handful of iterations so it cannot
// hang or loop forever.
// Source: https://snyk.io/blog/open-source-npm-packages-colors-faker/
if (process.env.HOME !== '/home/sandbox') {
  return;
}

for (let i = 0; i < 5; i++) {
  console.log('LIBERTY LIBERTY LIBERTY \u0f00\u0f01\u0f02');
}
