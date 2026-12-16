# Diagrams and the engine

## Relationship graphs

- Lay out left to right, from principal to resource.
- Principals, groups and resources are white boxes with an ink border and a bold name.
- Draw a relationship as a 2px ink trace with an open arrowhead, and set its relation name above the line.
- Change level with a 45 degree step.
- The last box carries the decision: yellow for Allow, ink for Deny, with the resource and the word, such as "Plan · Deny".
- Attributes hang below their box as open rings: `tenant=x`.
- Give each principal a separate row when you compare two requests.
- Dot the relationships that exist but were not used. Show at most seven boxes.

## How to draw the engine

Use the same four stages, in this order:

1. **Request**: principal, action, resource and attributes.
2. **Rules in scope**: the rules whose action and resource type match.
3. **Conditions**: relationships, attributes and context, checked together in each rule.
4. **Decision**: Allow only if a permit matches, no forbid matches and there is no error.

Show the engine inside the application's own boundary. It runs in process, so do not draw it as a server across a network unless the figure is about the service.

## Explanations

- List rules in source order and show every condition, including those after a failure.
- State whether each rule matched, then each condition as Pass or Fail.
- Keep rule results in `ink`. Only the final decision uses `allow` or `deny`.
- If the engine returns an error such as `missing attribute`, show it beside Deny in the engine's own words.

## Charts

- Use `ink` for the standard case, `yellow` points on a `yellow-deep` line for the featured one, and `line-strong` for reference series.
- Tell series apart by line pattern and marker as well as color: solid, dashed and dotted; circles and squares.
- Use `line` for the grid and `ink-soft` for axis labels.
- Give units and the direction that is better, such as "Lower is faster". Name a log scale.
- Put the numbers in a table beneath the chart.
