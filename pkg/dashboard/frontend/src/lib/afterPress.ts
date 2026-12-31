// afterPress: what a blur sets off (a field's message once the person left it, held live updates landing, a list
// closing) runs once the press that moved the focus has finished. A press blurs the field on pointerdown and clicks on
// pointerup: anything drawn in between moves the control under the pointer, and the click lands on whatever holds
// both ends (the builder's found-workload pick clicked its form, path-graph live: "Name the workload to adopt"). With
// no press under way (a Tab, a script) it runs at once. Every blur and focusout handler goes through it
// (afterPress.arch.test.ts).
let down = false;
const queued: (() => void)[] = [];
if (typeof window !== 'undefined') {
  addEventListener('pointerdown', () => { down = true; }, true);
  // the click follows pointerup in the same task; a task after it, the press is over
  const done = () => { if (!down) return; down = false; setTimeout(() => { for (const f of queued.splice(0)) f(); }); };
  addEventListener('pointerup', done, true);
  addEventListener('pointercancel', done, true);
  addEventListener('dragend', done, true);
}
export function afterPress(fn: () => void): void { if (down) queued.push(fn); else fn(); }
