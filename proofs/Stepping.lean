import Init

namespace Kont

variable {Op A S T : Type} {Reply : Op → Type}

/-- A suspended host computation carries the reply type of its operation. -/
structure Marker (Op : Type) (Reply : Op → Type) (S : Type) where
  op : Op
  resume : Reply op → S

abbrev Raw (Op : Type) (Reply : Op → Type) (A S : Type) := Sum A (Marker Op Reply S)

inductive Frontier (Op : Type) (Reply : Op → Type) (A S : Type) where
  | returned (value : A)
  | pending (op : Op) (next : Reply op → S)
  | rejected

def classify : Raw Op Reply A S → Frontier Op Reply A S
  | .inl a => .returned a
  | .inr m => .pending m.op m.resume

inductive Expr (Op : Type) (Reply : Op → Type) (A S : Type) where
  | saved (value : A)
  | capture (slot : Option (Marker Op Reply S))

def reify : Raw Op Reply A S → Expr Op Reply A S
  | .inl a => .saved a
  | .inr m => .capture (some m)

/-- All aliases read the same capture slot. The second component is its new state. -/
def take : Expr Op Reply A S → Frontier Op Reply A S × Expr Op Reply A S
  | .saved a => (.returned a, .saved a)
  | .capture none => (.rejected, .capture none)
  | .capture (some m) => (.pending m.op m.resume, .capture none)

theorem first_observation (raw : Raw Op Reply A S) :
    (take (reify raw)).1 = classify raw := by cases raw <;> rfl

theorem capture_transfers_once (m : Marker Op Reply S) :
    let first := take (Expr.capture (A := A) (some m))
    first.1 = .pending m.op m.resume ∧ take first.2 = (.rejected, first.2) := ⟨rfl, rfl⟩

theorem saved_answer_reusable (a : A) :
    take (Expr.saved (Op := Op) (Reply := Reply) (S := S) a) = (.returned a, .saved a) := rfl

inductive Decision (R : Type) where
  | resume (reply : R)
  | discard
  | wait

abbrev Driver (Op : Type) (Reply : Op → Type) := (op : Op) → Decision (Reply op)

inductive Event (Op : Type) (Reply : Op → Type) (A : Type) where
  | observed (op : Op)
  | waited
  | invoked (op : Op) (reply : Reply op)
  | returned (value : A)
  | discarded
  | rejected

/-- Waiting keeps the issued suspension. Only a reply evaluates the next host state. -/
def runPrefix (observe : S → Frontier Op Reply A S) :
    List (Driver Op Reply) → Frontier Op Reply A S → List (Event Op Reply A)
  | _, .returned a => [.returned a]
  | _, .rejected => [.rejected]
  | [], .pending op _ => [.observed op]
  | act :: rest, .pending op next => match act op with
    | .wait => .observed op :: .waited :: runPrefix observe rest (.pending op next)
    | .discard => [.observed op, .discarded]
    | .resume v => .observed op :: .invoked op v :: runPrefix observe rest (observe (next v))

theorem wait_keeps_pending (observe : S → Frontier Op Reply A S)
    (op : Op) (next : Reply op → S) (act : Driver Op Reply) (rest : List (Driver Op Reply))
    (waiting : act op = .wait) :
    runPrefix observe (act :: rest) (.pending op next) =
      .observed op :: .waited :: runPrefix observe rest (.pending op next) := by
  simp [runPrefix, waiting]

theorem discard_skips_callback (observe : S → Frontier Op Reply A S)
    (op : Op) (next : Reply op → S) (act : Driver Op Reply) (rest : List (Driver Op Reply))
    (stop : act op = .discard) :
    runPrefix observe (act :: rest) (.pending op next) = [.observed op, .discarded] := by
  simp [runPrefix, stop]

def mapResidual (embed : S → T) : Frontier Op Reply A S → Frontier Op Reply A T
  | .returned a => .returned a
  | .rejected => .rejected
  | .pending op next => .pending op (fun v => embed (next v))

/-- A single-step simulation preserves every finite interaction prefix. -/
theorem prefix_simulation (left : S → Frontier Op Reply A S) (right : T → Frontier Op Reply A T)
    (embed : S → T) (step : ∀ s, right (embed s) = mapResidual embed (left s))
    (acts : List (Driver Op Reply)) (f : Frontier Op Reply A S) :
    runPrefix right acts (mapResidual embed f) = runPrefix left acts f := by
  induction acts generalizing f with
  | nil => cases f <;> rfl
  | cons act rest ih =>
    cases f with
    | returned a => rfl
    | rejected => rfl
    | pending op next =>
      cases decision : act op with
      | resume v =>
        simpa [runPrefix, mapResidual, decision, step] using ih (left (next v))
      | discard => simp [mapResidual, runPrefix, decision]
      | wait =>
        simpa [runPrefix, mapResidual, decision] using ih (.pending op next)

inductive Cursor (Op : Type) (Reply : Op → Type) (A S : Type) where
  | entry (expr : Expr Op Reply A S)
  | running (s : S)

/-- Once an entry transfers its marker, successors go through the native classifier. -/
def observeCursor (host : S → Raw Op Reply A S) :
    Cursor Op Reply A S → Frontier Op Reply A (Cursor Op Reply A S)
  | .entry e => mapResidual Cursor.running (take e).1
  | .running s => mapResidual Cursor.running (classify (host s))

theorem reify_step_prefix (host : S → Raw Op Reply A S) (s : S) (acts : List (Driver Op Reply)) :
    runPrefix (observeCursor host) acts (observeCursor host (.entry (reify (host s)))) =
    runPrefix (fun x => classify (host x)) acts (classify (host s)) := by
  rw [observeCursor, first_observation]
  exact prefix_simulation _ _ Cursor.running (fun _ => rfl) acts (classify (host s))

variable {B U : Type}

/-- Only a returned answer enters the continuation. Either side can suspend. -/
def bindFront (k : A → Frontier Op Reply B U) :
    Frontier Op Reply A S → Frontier Op Reply B (S ⊕ U)
  | .returned a => mapResidual Sum.inr (k a)
  | .pending op next => .pending op (fun v => .inl (next v))
  | .rejected => .rejected

def bindStep (source : S → Frontier Op Reply A S) (after : U → Frontier Op Reply B U)
    (k : A → Frontier Op Reply B U) : S ⊕ U → Frontier Op Reply B (S ⊕ U)
  | .inl s => bindFront k (source s)
  | .inr u => mapResidual Sum.inr (after u)

theorem bind_map (embed : S → T) (k : A → Frontier Op Reply B U) (f : Frontier Op Reply A S) :
    bindFront k (mapResidual embed f) = mapResidual (Sum.map embed id) (bindFront k f) := by
  cases f with
  | returned a =>
    simp only [mapResidual, bindFront]
    cases k a <;> rfl
  | pending | rejected => rfl

/-- A simulation survives a common effectful, answer-type-changing continuation. -/
theorem bind_prefix (left : S → Frontier Op Reply A S) (right : T → Frontier Op Reply A T)
    (embed : S → T) (step : ∀ s, right (embed s) = mapResidual embed (left s))
    (after : U → Frontier Op Reply B U) (k : A → Frontier Op Reply B U)
    (acts : List (Driver Op Reply)) (f : Frontier Op Reply A S) :
    runPrefix (bindStep right after k) acts (bindFront k (mapResidual embed f)) =
      runPrefix (bindStep left after k) acts (bindFront k f) := by
  rw [bind_map]
  apply prefix_simulation
  intro x
  cases x with
  | inl s =>
    change bindFront k (right (embed s)) = _
    rw [step, bind_map]
    rfl
  | inr u =>
    change mapResidual Sum.inr (after u) =
      mapResidual (Sum.map embed id) (mapResidual Sum.inr (after u))
    cases after u <;> rfl

inductive Attempt where | resume | discard
inductive Outcome where | invoke | release | reject

def win : Attempt → Outcome
  | .resume => .invoke
  | .discard => .release

def claim (modulus count : Nat) (use : Attempt) : Outcome :=
  if (count + 1) % modulus = 1 then win use else .reject

/-- Attempts on one shared handle in the modification order of its atomic counter. -/
def outcomes (modulus count : Nat) : List Attempt → List Outcome
  | [] => []
  | use :: rest =>
    claim modulus count use :: outcomes modulus ((count + 1) % modulus) rest

theorem spent_rejects (modulus : Nat) (uses : List Attempt) (count : Nat)
    (spent : 0 < count) (bound : count + uses.length < modulus) :
    outcomes modulus count uses = uses.map (fun _ => Outcome.reject) := by
  induction uses generalizing count with
  | nil => rfl
  | cons use rest ih =>
    simp only [List.length_cons] at bound
    have small : count + 1 < modulus := by omega
    have late : count + 1 ≠ 1 := by omega
    simp only [outcomes, claim, Nat.mod_eq_of_lt small, ite_eq_right late, List.map_cons]
    rw [ih (count + 1) (by omega) (by omega)]

theorem first_attempt_owns (modulus : Nat) (use : Attempt) (rest : List Attempt)
    (bound : (use :: rest).length < modulus) :
    outcomes modulus 0 (use :: rest) = win use :: rest.map (fun _ => Outcome.reject) := by
  simp only [List.length_cons] at bound
  have small : 1 < modulus := by omega
  simp [outcomes, claim, Nat.mod_eq_of_lt small, spent_rejects modulus rest 1 (by omega) (by omega)]

/-- Precisely when can a discarding caller identify its own win from the report alone? -/
theorem discard_observation_iff {O : Type} [DecidableEq O] (report : Outcome → O)
    (modulus : Nat) (capacity : 2 < modulus) :
    (∃ owns : O → Bool, ∀ count, count + 1 < modulus →
      owns (report (claim modulus count .discard)) = decide (count = 0)) ↔
    report .release ≠ report .reject := by
  constructor
  · rintro ⟨owns, correct⟩ same
    have first := correct 0 (by omega)
    have second := correct 1 capacity
    have small : 1 < modulus := Nat.lt_trans (by decide) capacity
    simp only [claim, Nat.mod_eq_of_lt small, Nat.mod_eq_of_lt capacity, win,
      ite_eq_left, ite_eq_right (show 2 ≠ 1 by decide), same] at first second
    exact Bool.noConfusion (first.symm.trans second)
  · intro different
    refine ⟨fun o => decide (o = report .release), ?_⟩
    intro count bound
    rw [claim, Nat.mod_eq_of_lt bound]
    cases count with
    | zero => exact decide_eq_true rfl
    | succ n =>
      rw [ite_eq_right (show n + 1 + 1 ≠ 1 by omega)]
      exact decide_eq_false (Ne.symm different)

variable {X E : Type}

/-- External events have their own state and can still occur after a claim. -/
def interleave (advance : X → E → X) (modulus : Nat) :
    Nat → X → List (Attempt ⊕ E) → List Outcome × X
  | _, x, [] => ([], x)
  | count, x, .inl use :: rest =>
    let (os, y) := interleave advance modulus ((count + 1) % modulus) x rest
    (claim modulus count use :: os, y)
  | count, x, .inr e :: rest => interleave advance modulus count (advance x e) rest

theorem owner_projection (advance : X → E → X) (modulus count : Nat) (x : X)
    (events : List (Attempt ⊕ E)) :
    interleave advance modulus count x events =
      (outcomes modulus count (events.filterMap Sum.getLeft?),
       (events.filterMap Sum.getRight?).foldl advance x) := by
  induction events generalizing count x with
  | nil => rfl
  | cons event rest ih =>
    cases event <;> simp [interleave, ih, List.filterMap_cons, Sum.getLeft?, Sum.getRight?, outcomes]

#print axioms first_observation
#print axioms capture_transfers_once
#print axioms saved_answer_reusable
#print axioms wait_keeps_pending
#print axioms discard_skips_callback
#print axioms prefix_simulation
#print axioms reify_step_prefix
#print axioms bind_map
#print axioms bind_prefix
#print axioms spent_rejects
#print axioms first_attempt_owns
#print axioms discard_observation_iff
#print axioms owner_projection

end Kont
