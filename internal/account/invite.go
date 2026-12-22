package account

type NewInvite struct {
	Auth   string `json:"auth"`
	Key    string `json:"key"`
	Person string `json:"person"`
}

func (a *Accounts) AddInvite(s Session, hid string, n NewInvite) (InviteInfo, error) {
	var out InviteInfo
	err := a.change(s, hid, false, func(*member) error {
		if !isProof(n.Auth) || !isSealed(n.Key) || !isPerson(n.Person) {
			return ErrBad
		}
		now, count := a.now(), 0
		for id, i := range a.st.Invites {
			if i.Expires <= now.UnixMilli() {
				delete(a.st.Invites, id)
			} else if i.Household == hid {
				count++
			}
		}
		if count >= maxInvites {
			return &Problem{409, "too_many", "There are too many open invites. Cancel one first."}
		}
		i := &invite{ID: randomID(9), Household: hid, By: s.Account, Person: n.Person, Auth: Hash(n.Auth), Key: n.Key, Expires: now.Add(inviteLife).UnixMilli()}
		a.st.Invites[i.ID] = i
		out = InviteInfo{i.ID, i.Person, i.Expires}
		return nil
	})
	return out, err
}

func (a *Accounts) CancelInvite(s Session, hid, id string) error {
	return a.change(s, hid, false, func(*member) error {
		if i := a.st.Invites[id]; i != nil && i.Household == hid {
			delete(a.st.Invites, id)
		}
		return nil
	})
}

// find needs mu held.
func (a *Accounts) findInvite(id, auth string) (*invite, error) {
	i := a.st.Invites[id]
	if i == nil || i.Expires <= a.now().UnixMilli() || !same(Hash(auth), i.Auth) {
		return nil, errInvite
	}
	return i, nil
}

type OpenedInvite struct {
	Household string `json:"household"`
	Label     string `json:"label"`
	Key       string `json:"key"`
	Member    bool   `json:"member"` // the caller is already in it
}

func (a *Accounts) OpenInvite(s *Session, id, auth string) (OpenedInvite, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	i, err := a.findInvite(id, auth)
	if err != nil {
		return OpenedInvite{}, err
	}
	out := OpenedInvite{Household: i.Household, Label: a.st.Households[i.Household].Label, Key: i.Key}
	if s != nil {
		_, out.Member = a.membership(s.Account, i.Household)
	}
	return out, nil
}

// Join uses an invite up, for the signed-in account or a new one.
func (a *Accounts) Join(s *Session, id, auth, key string, n *Signup, device string) (hid, token string, err error) {
	err = func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		i, err := a.findInvite(id, auth)
		if err != nil {
			return err
		}
		if !isSealed(key) || (s == nil) == (n == nil) {
			return ErrBad
		}
		count, person := 0, i.Person
		for _, m := range a.st.Members {
			if m.Household == i.Household {
				count++
				if m.Person == person {
					person = "" // taken since the invite was made; they can pick again
				}
			}
		}
		if count >= maxMembers {
			return &Problem{409, "too_many", "This household is full."}
		}
		var acct string
		if s != nil {
			acct = s.Account
			if _, already := a.membership(acct, i.Household); already {
				return &Problem{409, "exists", "You're already in this household."}
			}
		} else {
			x, err := a.create(*n)
			if err != nil {
				return err
			}
			acct = x.ID
			token = a.newSession(acct, device)
		}
		a.st.Members = append(a.st.Members, member{Account: acct, Household: i.Household, Person: person, Key: key, Joined: a.now().UnixMilli()})
		delete(a.st.Invites, id)
		hid = i.Household
		return nil
	}()
	if err != nil {
		return "", "", err
	}
	return hid, token, a.save()
}
