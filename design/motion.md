# Motion

Motion shows the order of work: a signal runs along the traces and the decision fills.

| Move | Duration | Easing | Use |
| --- | --- | --- | --- |
| Quick | `duration-quick` | linear | Hover, press, focus |
| Trace | `duration-trace` | `ease-trace` | A signal runs along one relationship |
| Decision | `duration-decision` | linear | The Allow or Deny fill appears |

## Replaying a decision

1. A solid dot leaves the principal and follows each relationship in turn.
2. The open rings of the attributes fill as they are read.
3. Conditions mark Pass or Fail in source order.
4. The decision fills last.

Keep the whole replay under two seconds. In product screens, show the result at once and replay only on request: the engine answers in microseconds, and the interface should not pretend otherwise.

- Circuit art may draw its traces once as a page opens. It never loops.
- Nothing bounces, spins or pulses. A Deny does not shake.
- With reduced motion on, show the final state immediately.
