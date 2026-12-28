package command

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocpp/grpc16/internal/pbconv"
	"github.com/evcorehq/ocpp16messages/getlocallistversion"
	"github.com/evcorehq/ocpp16messages/sendlocallist"
	types "github.com/evcorehq/ocpp16types"
	pb "github.com/evcorehq/ocppapi/ocpp16/command"
)

// GetLocalListVersion sends GetLocalListVersion.req (OCPP 1.6, section 5.10).
func (s *Server) GetLocalListVersion(
	ctx context.Context,
	req *pb.GetLocalListVersionRequest,
) (*pb.GetLocalListVersionResponse, error) {
	conf, err := send[getlocallistversion.Req, getlocallistversion.Conf](
		ctx, s.caller, req.GetStationId(), getlocallistversion.NewReq(),
	)
	if err != nil {
		return nil, err
	}

	return &pb.GetLocalListVersionResponse{
		ListVersion: conf.ListVersion().Value(),
	}, nil
}

// SendLocalList sends SendLocalList.req (OCPP 1.6, section 5.15).
func (s *Server) SendLocalList(
	ctx context.Context,
	req *pb.SendLocalListRequest,
) (*pb.SendLocalListResponse, error) {
	request, err := sendLocalListRequest(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[sendlocallist.Req, sendlocallist.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.SendLocalListResponse{
		Status: pbconv.ProtoValue[pb.UpdateStatus](
			conf.Status(), updateStatuses(),
		),
	}, nil
}

// sendLocalListRequest builds SendLocalList.req (OCPP 1.6, section 6.41) from
// its proto request.
func sendLocalListRequest(
	req *pb.SendLocalListRequest,
) (sendlocallist.Req, error) {
	version, err := pbconv.Integer("listVersion", req.GetListVersion())
	if err != nil {
		return sendlocallist.Req{}, err
	}

	list, err := authorizationList(req.GetLocalAuthorizationList())
	if err != nil {
		return sendlocallist.Req{}, err
	}

	update, err := pbconv.SpecValue(
		"updateType", req.GetUpdateType(), updateTypes(),
	)
	if err != nil {
		return sendlocallist.Req{}, err
	}

	return sendlocallist.NewReq(sendlocallist.ReqFields{
		ListVersion:            version,
		LocalAuthorizationList: list,
		UpdateType:             update,
	})
}

// authorizationList returns the localAuthorizationList of its proto form.
func authorizationList(
	entries []*pb.AuthorizationData,
) ([]types.AuthorizationData, error) {
	list := make([]types.AuthorizationData, len(entries))

	for index, entry := range entries {
		field := fmt.Sprintf("localAuthorizationList[%d]", index)

		data, err := authorizationData(field, entry)
		if err != nil {
			return nil, err
		}

		list[index] = data
	}

	return list, nil
}

// authorizationData returns the AuthorizationData (section 7.1) of its proto
// form. An entry without idTagInfo deletes its idTag in a Differential
// update.
func authorizationData(
	field string,
	entry *pb.AuthorizationData,
) (types.AuthorizationData, error) {
	tag, err := pbconv.IdToken(field+".idTag", entry.GetIdTag())
	if err != nil {
		return types.AuthorizationData{}, err
	}

	var info *types.IdTagInfo

	if entry.GetIdTagInfo() != nil {
		given, err := pbconv.IdTagInfo(
			field+".idTagInfo", entry.GetIdTagInfo(),
		)
		if err != nil {
			return types.AuthorizationData{}, err
		}

		info = &given
	}

	return types.NewAuthorizationData(types.AuthorizationDataFields{
		IdTag:     tag,
		IdTagInfo: info,
	})
}
