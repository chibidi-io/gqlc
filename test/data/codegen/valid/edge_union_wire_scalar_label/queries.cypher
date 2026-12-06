// name: EitherEdge :many
MATCH (:true)-[r:false|null]->(:Other) RETURN r
