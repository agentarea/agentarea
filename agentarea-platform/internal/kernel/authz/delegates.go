package authz

// DelegateGrant lets agent delegatorID hand work to agent delegateID: the
// delegator invokes the delegate (ADR-0046). It is written when the delegate
// is configured on the delegator, by someone who may invoke the delegate, and
// deleted when the delegate is removed or the delegator is gone.
func DelegateGrant(delegatorID, delegateID string) Tuple {
	return Tuple{User: AgentSubject(delegatorID), Relation: RelInvoker, Object: ObjectRef(TypeResource, delegateID)}
}
