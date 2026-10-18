// In-memory only. Responses started before an authentication change are obsolete.
let generation = 0;
export const authGeneration = () => generation;
export const advanceAuthGeneration = () => ++generation;
