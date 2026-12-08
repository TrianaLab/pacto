---
"@pacto/core": patch
---

The MCP server leads an agent to its flow prompts, to `pacto_impact` and to `pacto_feedback`. Its instructions name every flow prompt (`pacto_create_infrastructure`, `pacto_promote`, `pacto_investigate`, `fix_problem`, `fix_all_in_scope` and `prepare_decision`) and say to read the matching one before a change of more than one step, to run `pacto_impact` on a contract change before publishing it and to report a tool answer that did not help with `pacto_feedback`. Each tool that changes something (`pacto_edit`, `pacto_publish`, `pacto_block_plan`, `pacto_block_publish`, `pacto_block_withdraw`, `pacto_delivery_operation_propose` and `pacto_delivery_cancel`) names its flow prompt or `pacto_impact` in one short sentence.
