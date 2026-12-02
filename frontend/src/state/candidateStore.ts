 import { Candidate, Analysis, Resume
  } from "../types/candidate";

  //stirage interface
  export interface CandidateStore {
    //curren user
    candidate: Candidate | null;

    //token
    token: string | null;

    //resumes list
    resumes: Resume[];

    //analyses list
    analyses: Analysis[];

    //loading flag
    loading: boolean;

    error: string | null;
  }

  export const initialState: CandidateStore = {
  candidate: null,
  token: null,
  resumes: [],
  analyses: [],
  loading: false,
  error: null,
};